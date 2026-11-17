package mqtt

import "testing"

func TestRepliesMatchRequestAndParseEveryRow(t *testing.T) {
	s := &Session{}
	ch, stop := s.WaitForReply("OpenWindow", "new", true)
	defer stop()
	s.NoteReply([]byte(`[{"command_code":"OpenWindow","service_req_id":"old","success":true}]`))
	select {
	case <-ch:
		t.Fatal("accepted an old request ID")
	default:
	}
	s.NoteReply([]byte(`[{"command_code":"OpenWindow"},{"command_code":"OpenWindow","service_req_id":"new","code":200}]`))
	select {
	case got := <-ch:
		if !got.Success || got.ServiceReqID != "new" {
			t.Fatalf("unexpected reply: %+v", got)
		}
	default:
		t.Fatal("matching reply was missed")
	}
}

func TestReplyWithoutIDCanBeDisabled(t *testing.T) {
	s := &Session{}
	ch, stop := s.WaitForReply("OpenWindow", "new", false)
	defer stop()
	s.NoteReply([]byte(`[{"command_code":"OpenWindow","success":true}]`))
	select {
	case <-ch:
		t.Fatal("accepted an ambiguous reply")
	default:
	}
	s.NoteReply([]byte(`[{"command_code":"OpenWindow","service_req_id":"new","success":false,"code":1032}]`))
	select {
	case got := <-ch:
		if got.Success || got.Code != 1032 {
			t.Fatalf("unexpected reply: %+v", got)
		}
	default:
		t.Fatal("matching rejection was missed")
	}
}

func TestReplyWithoutIDRemainsCompatible(t *testing.T) {
	s := &Session{}
	ch, stop := s.WaitForReply("QueryVehicleInfo", "new", true)
	defer stop()
	s.NoteReply([]byte(`[{"command_code":"QueryVehicleInfo","success":true}]`))
	select {
	case <-ch:
	default:
		t.Fatal("legacy reply was missed")
	}
}
