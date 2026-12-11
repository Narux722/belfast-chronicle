package gateway

import (
	"context"
	"crypto/pbkdf2" // motor: the salted, slow password hash
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex" // motor: (the password hash)
	"errors"
	"fmt"
	"strconv" // motor: (the password hash)
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The inner login (LoginType.PLATFORM_INNER, sdkmgr.lua GetLoginType) is the
// client's own username / password panel, used instead of the SDK when the
// gateway is on 10.0.x.x or the device has server_config.txt. Its User has
// type 2, arg1 the username and arg2 the password (loginpanelview.lua).
const innerLoginType = 2

// Results of an inner login / registration, as the client handles them
// (LoginMediator GAME.USER_LOGIN_FAILED / GAME.USER_REGISTER_FAILED, the
// texts are error_message[n]):
const (
	// "Data Does Not Exist.": the login failure that switches to the
	// register panel.
	innerUnknownUser = 20
	// "Error Parameter.": back to the login panel.
	innerWrongPassword = 9
	// "Invalid Input.": the register failure, shown in a message box.
	innerRegisterRefused = 1
)

// motor: an inner account keeps its password as a salted, slow hash
// (PBKDF2-HMAC-SHA256, as the OWASP Password Storage Cheat Sheet advises for
// the standard library), written "pbkdf2-sha256$<iterations>$<salt>$<key>"
// with the salt and the key in hex. An account made before keeps the unsalted
// SHA-256 of its password (32 bytes): it still logs in, and its next login
// replaces it.
const (
	passwordScheme        = "pbkdf2-sha256"
	passwordIterations    = 600_000
	passwordMaxIterations = 10_000_000
	passwordSaltSize      = 16
)

func passwordHash(password string) ([]byte, error) {
	salt := make([]byte, passwordSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "%s$%d$%x$%x", passwordScheme, passwordIterations, salt, key), nil
}

// motor: passwordMatches says whether password is the one hash keeps, and
// whether hash is of the old unsalted form, to be replaced.
func passwordMatches(hash []byte, password string) (ok, old bool) {
	if len(hash) == sha256.Size {
		sum := sha256.Sum256([]byte(password))
		return subtle.ConstantTimeCompare(hash, sum[:]) == 1, true
	}
	parts := strings.Split(string(hash), "$")
	if len(parts) != 4 || parts[0] != passwordScheme {
		return false, false
	}
	iterations, err := strconv.Atoi(parts[1])
	salt, saltErr := hex.DecodeString(parts[2])
	want, keyErr := hex.DecodeString(parts[3])
	if err != nil || saltErr != nil || keyErr != nil || iterations < 1 || iterations > passwordMaxIterations || len(want) == 0 {
		return false, false
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	return err == nil && subtle.ConstantTimeCompare(key, want) == 1, false
}

// motor: InnerPasswordHash is what an inner account keeps of its password,
// for what makes an account outside the gateway (the account command).
func InnerPasswordHash(password string) ([]byte, error) { return passwordHash(password) }

// motor: InnerPasswordMatches says whether password is the one an inner
// account keeps in hash, in either form.
func InnerPasswordMatches(hash []byte, password string) bool {
	ok, _ := passwordMatches(hash, password)
	return ok
}

// handleRegister answers UserRegisterCommand (CS_10001, the register panel):
// it creates the inner account, the client then logs into it with CS_10020.
// The panel only sends the username, password and mail_box are "".
func (gateway *Gateway) handleRegister(client *connection.Client, req *protobuf.CS_10001) error {
	username := req.GetAccount()
	if username == "" {
		return client.Send(&protobuf.SC_10002{Result: proto.Uint32(innerRegisterRefused)})
	}
	hash, err := passwordHash(req.GetPassword()) // motor: a salted, slow hash
	if err != nil {
		return err
	}
	account := accountID("inner\x00" + username) // motor: the log names the account by its id, not by its username
	created, err := gateway.DB.CreateInnerAccount(context.Background(), db.CreateInnerAccountParams{
		Username:     username,
		PasswordHash: hash, // motor: the salted hash made above
		MailBox:      req.GetMailBox(),
		AccountID:    account, // motor: the id made above
		RegisteredAt: time.Now().Unix(),
	})
	if err != nil {
		return err
	}
	if created == 0 {
		logger.LogEvent("Gateway", "Register", fmt.Sprintf("a username already taken (%s)", client.IP), logger.LOG_LEVEL_WARN) // motor: no username in the log
		return client.Send(&protobuf.SC_10002{Result: proto.Uint32(innerRegisterRefused)})
	}
	logger.LogEvent("Gateway", "Register", fmt.Sprintf("inner account %d from %s", account, client.IP), logger.LOG_LEVEL_INFO) // motor: no username in the log
	return client.Send(&protobuf.SC_10002{Result: proto.Uint32(0)})
}

// innerAccount checks an inner login (CS_10020 login_type 2): the account id
// of username, or the non-zero result to refuse it with.
func (gateway *Gateway) innerAccount(username, password string) (uint32, uint32, error) {
	account, err := gateway.DB.GetInnerAccount(context.Background(), username)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, innerUnknownUser, nil
	}
	if err != nil {
		return 0, 0, err
	}
	ok, old := passwordMatches(account.PasswordHash, password) // motor: a salted, slow hash
	if !ok {
		return 0, innerWrongPassword, nil
	}
	if old { // motor: an account made before moves to the salted hash
		hash, err := passwordHash(password)
		if err == nil {
			err = gateway.DB.AdminSetInnerPassword(context.Background(), db.AdminSetInnerPasswordParams{PasswordHash: hash, AccountID: account.AccountID})
		}
		if err != nil {
			logger.LogEvent("Gateway", "Login", fmt.Sprintf("inner account %d keeps its old password hash: %v", account.AccountID, err), logger.LOG_LEVEL_WARN) // motor: no username in the log
		}
	}
	return account.AccountID, 0, nil
}
