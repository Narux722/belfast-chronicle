package connection

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestEngine_Left_Stories: what the game's own network code did around a cut,
// every story of testdata/left_stories.txt. What can only be the same request
// is answered; what is a new one, or can be, is done.
func TestEngine_Left_Stories(t *testing.T) {
	stories, err := os.ReadFile("testdata/left_stories.txt")
	if err != nil {
		t.Fatal(err)
	}
	const build = 12002
	counts := map[string]int{}
	for line := range strings.Lines(string(stories)) {
		what, story, is := strings.Cut(strings.TrimSpace(line), "\t")
		if !is || line[0] == '#' {
			continue
		}
		counts[what]++
		for _, number := range []int{7, 65000} {
			start := time.Now().Add(-10 * time.Minute)
			client := &Client{last: lastRequest{
				frame:   []byte{0, 6, 0, build >> 8, build & 0xff, byte(number >> 8), byte(number), 'x'},
				sent:    []byte{0, 5, 0, 0x2e, 0xe3, 0, 0},
				answers: []span{{0, 7}},
				done:    true,
			}}
			left := client.Left()
			<-left.ready
			left.at = start
			again := false
			for connection := range strings.SplitSeq(story, " | ") {
				client = &Client{}
				client.Carry(left)
				for _, step := range strings.Fields(connection) {
					n, err := strconv.ParseFloat(step[1:], 64)
					if err != nil {
						t.Fatalf("%q: %v", line, err)
					}
					client.packetIndex = number + int(n)
					switch step[0] {
					case '@':
						client.entered = start.Add(time.Duration(n * float64(time.Second)))
					case 'L':
						client.AnsweredBefore(csLoadPlayer, []byte("again"))
					case 'R':
						again, _ = client.AnsweredBefore(build, []byte("x"))
					}
				}
				left = client.Left()
			}
			if again != (what == "same") {
				t.Errorf("from %d, %s: answered as the same one: %t", number, strings.TrimSpace(line), again)
			}
		}
	}
	for _, what := range []string{"same", "new", "either"} {
		if counts[what] == 0 {
			t.Errorf("no story of a request that is %q", what)
		}
	}
}
