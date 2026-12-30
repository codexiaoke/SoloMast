package gitserver

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func TestAttachmentControlOverUnixSocket(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	actor, key := id.UserID(r.OwnerID), id.NewGitAttachment()
	want := delivery.AttachmentDigest{SizeBytes: 4, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("body")))}
	f.store.granted.Store(true)
	_, err := f.PutAttachment(ctx, r, id.NewUser(), key, want, strings.NewReader("body"))
	expectWriteFailure(t, err, 403, "FORBIDDEN")
	f.store.archived.Store(true)
	_, err = f.PutAttachment(ctx, r, actor, key, want, strings.NewReader("body"))
	expectWriteFailure(t, err, 409, "REPOSITORY_ARCHIVED")
	f.store.archived.Store(false)
	_, err = f.PutAttachment(ctx, r, actor, key, want, strings.NewReader("bad"))
	expectWriteFailure(t, err, 400, "INVALID_GIT_REQUEST")
	got, err := f.PutAttachment(ctx, r, actor, key, want, strings.NewReader("body"))
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	f.store.inactive.Store(true)
	expectWriteFailure(t, f.DeleteAttachment(ctx, r, actor, key), 403, "FORBIDDEN")
	f.store.inactive.Store(false)
	body, err := f.OpenAttachment(ctx, r, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || string(raw) != "body" {
		t.Fatal(err, string(raw))
	}
	if err = f.DeleteAttachment(ctx, r, actor, key); err != nil {
		t.Fatal(err)
	}
	_, err = f.OpenAttachment(ctx, r, key)
	expectWriteFailure(t, err, 404, "PATH_NOT_FOUND")
}
