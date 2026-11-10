package mqtt

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestSessionLogIncludesIdentityAndTopic(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	sess := &Session{ID: "tuid-1", DID: "did-1", Role: ProtocolData}
	sess.Logf("telemetry topic=%q mt=%s %s", "data/up", "data", `[{"value":1}]`)
	for _, want := range []string{`did="did-1"`, `mqtt_client_id="tuid-1"`, `channel="q05-data"`, `topic="data/up"`, `mt=data`, `"value":1`} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q in %s", want, output.String())
		}
	}
	output.Reset()
	sess.DID = ""
	sess.Remember("data/up", []byte("{}"))
	if !strings.Contains(output.String(), `did=""`) || !strings.Contains(output.String(), `mqtt_client_id="tuid-1"`) {
		t.Fatal(output.String())
	}
}
