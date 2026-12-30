package id_test

import (
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestTypeIDRoundTripAndValidation(t *testing.T) {
	t.Parallel()

	prj := id.NewProject()
	if !strings.HasPrefix(prj.String(), "prj_") {
		t.Fatalf("expected prj_ prefix, got %q", prj)
	}
	parsed, err := id.ParseProject(prj.String())
	if err != nil {
		t.Fatalf("ParseProject(%q) unexpected error: %v", prj, err)
	}
	if parsed != prj {
		t.Fatalf("got %q, want %q", parsed, prj)
	}

	// Cross-entity ID mix-ups must be rejected at the boundary.
	if _, err := id.ParseWorkspace(prj.String()); err == nil {
		t.Fatalf("ParseWorkspace accepted a project ID %q", prj)
	}

	ses := id.NewSession()
	if !strings.HasPrefix(ses.String(), "ses_") {
		t.Fatalf("expected ses_ prefix, got %q", ses)
	}
	if parsedSes, err := id.ParseSession(ses.String()); err != nil || parsedSes != ses {
		t.Fatalf("ParseSession(%q) = (%q, %v), want (%q, nil)", ses, parsedSes, err, ses)
	}
	if _, err := id.ParseEvent(ses.String()); err == nil {
		t.Fatalf("ParseEvent accepted a session ID %q", ses)
	}

	evt := id.NewEvent()
	if !strings.HasPrefix(evt.String(), "evt_") {
		t.Fatalf("expected evt_ prefix, got %q", evt)
	}
	if parsedEvt, err := id.ParseEvent(evt.String()); err != nil || parsedEvt != evt {
		t.Fatalf("ParseEvent(%q) = (%q, %v), want (%q, nil)", evt, parsedEvt, err, evt)
	}

	aud := id.NewAudit()
	if !strings.HasPrefix(aud.String(), "aud_") {
		t.Fatalf("expected aud_ prefix, got %q", aud)
	}
	if parsedAud, err := id.ParseAudit(aud.String()); err != nil || parsedAud != aud {
		t.Fatalf("ParseAudit(%q) = (%q, %v), want (%q, nil)", aud, parsedAud, err, aud)
	}

	tsk := id.NewTask()
	if parsed, err := id.ParseTask(tsk.String()); err != nil || parsed != tsk || !strings.HasPrefix(tsk.String(), "tsk_") {
		t.Fatalf("TaskID roundtrip failed: %q err=%v", tsk, err)
	}
	sec := id.NewSecret()
	if parsed, err := id.ParseSecret(sec.String()); err != nil || parsed != sec || !strings.HasPrefix(sec.String(), "sec_") {
		t.Fatalf("SecretID roundtrip failed: %q err=%v", sec, err)
	}
	mdl := id.NewModel()
	if parsed, err := id.ParseModel(mdl.String()); err != nil || parsed != mdl || !strings.HasPrefix(mdl.String(), "mdl_") {
		t.Fatalf("ModelID roundtrip failed: %q err=%v", mdl, err)
	}
	usg := id.NewUsage()
	if parsed, err := id.ParseUsage(usg.String()); err != nil || parsed != usg || !strings.HasPrefix(usg.String(), "usg_") {
		t.Fatalf("UsageID roundtrip failed: %q err=%v", usg, err)
	}
	cnv := id.NewConversation()
	if parsed, err := id.ParseConversation(cnv.String()); err != nil || parsed != cnv || !strings.HasPrefix(cnv.String(), "cnv_") {
		t.Fatalf("ConversationID roundtrip failed: %q err=%v", cnv, err)
	}
	msg := id.NewMessage()
	if parsed, err := id.ParseMessage(msg.String()); err != nil || parsed != msg || !strings.HasPrefix(msg.String(), "msg_") {
		t.Fatalf("MessageID roundtrip failed: %q err=%v", msg, err)
	}
	rpt := id.NewReport()
	if parsed, err := id.ParseReport(rpt.String()); err != nil || parsed != rpt || !strings.HasPrefix(rpt.String(), "rpt_") {
		t.Fatalf("ReportID roundtrip failed: %q err=%v", rpt, err)
	}
	mem := id.NewMemory()
	if parsed, err := id.ParseMemory(mem.String()); err != nil || parsed != mem || !strings.HasPrefix(mem.String(), "mem_") {
		t.Fatalf("MemoryID roundtrip failed: %q err=%v", mem, err)
	}

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "missing_underscore", raw: "prj01h42ve5p67asdfghjklqwerty"},
		{name: "too_short", raw: "prj_01h42"},
		{name: "uppercase_rejected", raw: "prj_01H42VE5P67ASDFGHJKLQWERTY"},
		{name: "overflow_first_char", raw: "prj_81h42ve5p67asdfghjklqwerty"},
		{name: "invalid_alphabet_l", raw: "prj_01h42ve5p67asdfghjklqwerty"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := id.ParseProject(tc.raw); err == nil {
				t.Fatalf("ParseProject(%q) succeeded, expected error", tc.raw)
			}
		})
	}
}
