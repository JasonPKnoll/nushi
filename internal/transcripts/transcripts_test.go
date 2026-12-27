package transcripts

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "transcripts")
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, dir
}

// reopen opens the store at dir again, as the daemon's next start does,
// and closes it as the test ends: Windows removes no folder a store
// still holds.
func reopen(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func ids(items []model.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.ID+"="+it.Text)
	}
	return strings.Join(out, " ")
}

func msg(id, text string) model.Item { return model.Item{ID: id, Kind: model.AgentMessage, Text: text} }

// add appends items in order, each after the one before it.
func add(t *testing.T, s *Store, chat, after string, items ...model.Item) {
	t.Helper()
	afters := make([]string, len(items))
	for i := range items {
		afters[i] = after
		after = items[i].ID
	}
	if err := s.Append(chat, items, afters); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, s *Store, chat string) []model.Item {
	t.Helper()
	items, err := s.Read(chat)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestAppendReadBack(t *testing.T) {
	s, dir := open(t)
	if items := read(t, s, "CHAT"); items != nil || s.Has("CHAT") {
		t.Fatalf("a chat without a copy reads %v", items)
	}
	img := model.Image{MimeType: "image/png", Data: []byte("png bytes")}
	add(t, s, "CHAT", "", model.Item{ID: "item-1", Kind: model.UserMessage, Text: "hi", Images: []model.Image{img}}, msg("m1", "hello"))
	add(t, s, "CHAT", "m1", msg("m1", "hello, whole"), model.Item{ID: "t1", Kind: model.ToolCall, Status: "completed", Images: []model.Image{img}})
	got := read(t, s, "CHAT")
	if ids(got) != "item-1=hi m1=hello, whole t1=" {
		t.Fatalf("read %s", ids(got))
	}
	if len(got[0].Images) != 1 || string(got[0].Images[0].Data) != "png bytes" || got[2].Images[0].MimeType != "image/png" {
		t.Errorf("images %+v", got[0].Images)
	}
	// Read back with its hash, the file's name, so it needn't be hashed again.
	if sum := sha256.Sum256(img.Data); got[0].Images[0].Hash != hex.EncodeToString(sum[:]) {
		t.Errorf("image read back with hash %q", got[0].Images[0].Hash)
	}
	pics, _ := os.ReadDir(filepath.Join(dir, "CHAT", imagesDir))
	if len(pics) != 1 { // the same image once
		t.Errorf("%d image files", len(pics))
	}
	for _, p := range []string{filepath.Join(dir, "CHAT", itemsFile), filepath.Join(dir, "CHAT", imagesDir, pics[0].Name())} {
		if fi, _ := os.Stat(p); testcheck.ModeBits && fi.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v", p, fi.Mode())
		}
	}
	for _, p := range []string{dir, filepath.Join(dir, "CHAT"), filepath.Join(dir, "CHAT", imagesDir)} {
		if fi, _ := os.Stat(p); testcheck.ModeBits && fi.Mode().Perm() != 0o700 {
			t.Errorf("%s is %v", p, fi.Mode())
		}
	}
}

// An item written after items that came later in the transcript (a tool
// call written once it ended) still takes its place, and one waiting for
// an item never written goes last.
func TestOrder(t *testing.T) {
	s, _ := open(t)
	add(t, s, "C", "", msg("a", "A"))
	if err := s.Append("C", []model.Item{msg("c", "C"), msg("d", "D")}, []string{"b", "c"}); err != nil {
		t.Fatal(err)
	}
	if got := ids(read(t, s, "C")); got != "a=A c=C d=D" {
		t.Fatalf("before b: %s", got)
	}
	add(t, s, "C", "a", msg("b", "B"))
	add(t, s, "C", "zz", msg("e", "E"))
	if got := ids(read(t, s, "C")); got != "a=A b=B c=C d=D e=E" {
		t.Fatalf("got %s", got)
	}
}

// An item written again while it waits is there once, as written last:
// placed when its After comes, at the end if it never does, and at once
// if it was written again after an item that is there.
func TestOrderWrittenAgainWhileWaiting(t *testing.T) {
	s, _ := open(t)
	add(t, s, "C", "", msg("a", "A"))
	add(t, s, "C", "b", msg("c", "C"))
	add(t, s, "C", "b", msg("c", "C again"))
	add(t, s, "C", "zz", msg("e", "E"))
	add(t, s, "C", "zz", msg("e", "E again"))
	if got := ids(read(t, s, "C")); got != "a=A c=C again e=E again" {
		t.Fatalf("waiting: %s", got)
	}
	add(t, s, "C", "a", msg("b", "B"))
	if got := ids(read(t, s, "C")); got != "a=A b=B c=C again e=E again" {
		t.Fatalf("placed: %s", got)
	}
	add(t, s, "D", "", msg("a", "A"))
	add(t, s, "D", "b", msg("c", "C"))
	add(t, s, "D", "a", msg("c", "C again"))
	add(t, s, "D", "a", msg("b", "B"))
	if got := ids(read(t, s, "D")); got != "a=A b=B c=C again" {
		t.Fatalf("written again after an item there: %s", got)
	}
}

// A copy written anew while an item was there twice (as an older daemon wrote one)
// reads with the item once, as written last.
func TestReadDuplicates(t *testing.T) {
	s, dir := open(t)
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, "C"), 0o700))
	lines := `{"item":{"ID":"a","Text":"A"}}
{"item":{"ID":"b","Text":"B"},"after":"a"}
{"item":{"ID":"c","Text":"C"},"after":"b"}
{"item":{"ID":"b","Text":"B again"},"after":"c"}
`
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "C", itemsFile), []byte(lines), 0o600))
	if got := ids(read(t, s, "C")); got != "a=A b=B again c=C" {
		t.Fatalf("got %s", got)
	}
}

// A copy v0.52.0-beta.7 wrote may hold the sign-in notice it gave a
// reopen refused for want of one (status "sign_in", a name the daemon no
// longer has): it reads as written, beside the rest, and reading leaves
// the file as it was.
func TestReadsABetasSignInNotice(t *testing.T) {
	s, dir := open(t)
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, "C"), 0o700))
	lines := `{"item":{"ID":"u1","Kind":1,"Text":"tidy the parser"}}
{"item":{"ID":"n1","Kind":8,"Text":"Sign in to reopen this chat.","Status":"sign_in"},"after":"u1"}
{"item":{"ID":"a1","Kind":2,"Text":"Done."},"after":"n1"}
`
	file := filepath.Join(dir, "C", itemsFile)
	testcheck.NoErr(t, os.WriteFile(file, []byte(lines), 0o600))
	items := read(t, s, "C")
	if got := ids(items); got != "u1=tidy the parser n1=Sign in to reopen this chat. a1=Done." {
		t.Fatalf("got %s", got)
	}
	if n := items[1]; n.Kind != model.Notice || n.Status != "sign_in" {
		t.Errorf("the notice: kind %d, status %q", n.Kind, n.Status)
	}
	if b, _ := os.ReadFile(file); string(b) != lines {
		t.Errorf("reading wrote the file: %s", b)
	}
}

func TestCutAndDrop(t *testing.T) {
	s, _ := open(t)
	add(t, s, "C", "", msg("a", "A"), msg("b", "B"), msg("c", "C"), msg("d", "D"))
	testcheck.NoErr(t, s.Drop("C", "b"))
	testcheck.NoErr(t, s.Cut("C", "d"))
	add(t, s, "C", "c", msg("e", "E"))
	if got := ids(read(t, s, "C")); got != "a=A c=C e=E" {
		t.Fatalf("got %s", got)
	}
	testcheck.NoErr(t, s.Cut("NONE", "a")) // a chat without a copy gets none
	if s.Has("NONE") {
		t.Error("a cut made a copy")
	}
}

// A cut of an item still waiting for its After (the copy missed an item)
// cuts it and what waits after it, as reading shows them: the rewound
// items don't come back before the next one.
func TestCutWhileWaiting(t *testing.T) {
	s, _ := open(t)
	add(t, s, "C", "", msg("a", "A"))
	add(t, s, "C", "never", msg("u1", "1"), msg("x1", "X1"), msg("u2", "2"), msg("x2", "X2"))
	testcheck.NoErr(t, s.Cut("C", "u2"))
	add(t, s, "C", "x1", msg("u3", "3"))
	if got := ids(read(t, s, "C")); got != "a=A u1=1 x1=X1 u3=3" {
		t.Fatalf("read: %s", got)
	}
	heads, err := s.Heads("C")
	testcheck.NoErr(t, err)
	var got []string
	for _, h := range heads {
		got = append(got, h.ID)
	}
	if strings.Join(got, " ") != "a u1 x1 u3" {
		t.Errorf("heads: %q", got)
	}
}

// A crash in the middle of a write leaves a last line without its end:
// reading skips it, and the next write starts a line of its own.
func TestCrashMidWrite(t *testing.T) {
	s, dir := open(t)
	add(t, s, "C", "", msg("a", "A"))
	f, err := os.OpenFile(filepath.Join(dir, "C", itemsFile), os.O_WRONLY|os.O_APPEND, 0)
	testcheck.NoErr(t, err)
	_, err = f.WriteString(`{"item":{"ID":"b","Kind":2,"Te`)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, f.Close())
	if got := ids(read(t, s, "C")); got != "a=A" {
		t.Fatalf("after the crash: %s", got)
	}
	s2 := reopen(t, dir) // the daemon again
	add(t, s2, "C", "a", msg("b", "B"))
	if got := ids(read(t, s2, "C")); got != "a=A b=B" {
		t.Fatalf("written after the crash: %s", got)
	}
	// A crash while an image was written leaves only its temporary file,
	// which the next start removes; an older daemon's names too.
	tmp := filepath.Join(dir, "C", imagesDir, ".nushi-XXXX")
	half := filepath.Join(dir, "C", ".nushi-YYYY") // a copy being written anew
	oldTmp := filepath.Join(dir, "C", imagesDir, strings.Repeat("0", 64)+".tmpXXXX")
	oldHalf := filepath.Join(dir, "C", itemsFile+".tmp")
	testcheck.NoErr(t, os.MkdirAll(filepath.Dir(tmp), 0o700))
	for _, p := range []string{tmp, half, oldTmp, oldHalf} {
		testcheck.NoErr(t, os.WriteFile(p, []byte("half"), 0o600))
	}
	reopen(t, dir)
	if got := ids(read(t, s2, "C")); got != "a=A b=B" {
		t.Fatalf("after the clean-up: %s", got)
	}
	for _, p := range []string{tmp, half, oldTmp, oldHalf} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s stayed: %v", p, err)
		}
	}
}

// The half-written line is cut off however long it is: longer than what's
// read of the file's end at a time, or the file's only line.
func TestCrashMidLongWrite(t *testing.T) {
	s, dir := open(t)
	add(t, s, "C", "", msg("a", "A"))
	half := `{"item":{"ID":"b","Kind":2,"Text":"` + strings.Repeat("x", 3*tailChunk+5)
	for chat, start := range map[string]string{"C": "", "D": half} {
		testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, chat), 0o700))
		f, err := os.OpenFile(filepath.Join(dir, chat, itemsFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		testcheck.NoErr(t, err)
		_, err = f.WriteString(start + half)
		testcheck.NoErr(t, err)
		testcheck.NoErr(t, f.Close())
	}
	s2 := reopen(t, dir)
	add(t, s2, "C", "a", msg("c", "C"))
	add(t, s2, "D", "", msg("d", "D"))
	if got := ids(read(t, s2, "C")); got != "a=A c=C" {
		t.Errorf("C: %s", got)
	}
	if got := ids(read(t, s2, "D")); got != "d=D" {
		t.Errorf("D: %s", got)
	}
}

// An append that fails (a full disk can leave part of its line) has the
// next one check the file's end again, so its first record isn't glued to
// the torn line and lost.
func TestFailedAppendRepairs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only file")
	}
	s, dir := open(t)
	add(t, s, "C", "", msg("a", "A"))
	name := filepath.Join(dir, "C", itemsFile)
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0)
	testcheck.NoErr(t, err)
	_, err = f.WriteString(`{"item":{"ID":"b","Kind":2,"Te`) // the failed append's part
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, f.Close())
	testcheck.NoErr(t, os.Chmod(name, 0o400))
	if err := s.Append("C", []model.Item{msg("b", "B")}, []string{"a"}); err == nil {
		t.Fatal("appended to a read-only file")
	}
	testcheck.NoErr(t, os.Chmod(name, 0o600))
	add(t, s, "C", "a", msg("c", "C"), msg("d", "D"))
	if got := ids(read(t, s, "C")); got != "a=A c=C d=D" {
		t.Fatalf("after a failed append: %s", got)
	}
}

func TestReplaceAndList(t *testing.T) {
	s, dir := open(t)
	img := model.Image{MimeType: "image/png", Data: []byte("old")}
	add(t, s, "BIG", "", model.Item{ID: "a", Kind: model.UserMessage, Text: strings.Repeat("x", 4000), Images: []model.Image{img}})
	add(t, s, "SMALL", "", msg("a", "A"))
	testcheck.NoErr(t, s.Replace("BIG", []model.Item{msg("n", "N"), msg("m", "M")}))
	if got := ids(read(t, s, "BIG")); got != "n=N m=M" {
		t.Fatalf("replaced: %s", got)
	}
	if pics, _ := os.ReadDir(filepath.Join(dir, "BIG", imagesDir)); len(pics) != 0 {
		t.Errorf("an image nothing names stayed: %v", pics)
	}
	add(t, s, "BIG", "m", msg("p", strings.Repeat("y", 5000)))
	list, err := s.List()
	testcheck.NoErr(t, err)
	if len(list) != 2 || list[0].Chat != "BIG" || list[1].Chat != "SMALL" || list[0].Bytes < 5000 || time.Since(list[0].Modified) > time.Minute {
		t.Fatalf("list %+v", list)
	}
	testcheck.NoErr(t, s.Delete("BIG"))
	if s.Has("BIG") || read(t, s, "BIG") != nil {
		t.Error("deleted, still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "BIG")); !os.IsNotExist(err) {
		t.Errorf("the chat's folder stayed: %v", err)
	}
}

// A file mostly of items written again is written anew when read.
func TestReadRewrites(t *testing.T) {
	s, dir := open(t)
	long := strings.Repeat("z", 64<<10)
	for i := range 40 {
		add(t, s, "C", "", msg("a", long+strings.Repeat("!", i)))
	}
	path := filepath.Join(dir, "C", itemsFile)
	before, _ := os.Stat(path)
	got := read(t, s, "C")
	after, _ := os.Stat(path)
	if len(got) != 1 || got[0].Text != long+strings.Repeat("!", 39) || after.Size() >= before.Size()/10 {
		t.Fatalf("%d items; %d bytes, then %d", len(got), before.Size(), after.Size())
	}
	if got := read(t, s, "C"); len(got) != 1 || got[0].Text != long+strings.Repeat("!", 39) {
		t.Fatal("rewritten wrong")
	}
}

// Names come only from checked chat ids: nothing outside the store's
// folder is touched.
func TestNames(t *testing.T) {
	s, dir := open(t)
	outside := filepath.Join(filepath.Dir(dir), "outside")
	testcheck.NoErr(t, os.MkdirAll(outside, 0o700))
	for _, bad := range []string{"", "..", "../outside", "a/b", ".", strings.Repeat("a", 65)} {
		if err := s.Append(bad, []model.Item{msg("a", "A")}, []string{""}); err == nil {
			t.Errorf("Append(%q) worked", bad)
		}
		if err := s.Delete(bad); err == nil {
			t.Errorf("Delete(%q) worked", bad)
		}
		if _, err := s.Read(bad); err == nil {
			t.Errorf("Read(%q) worked", bad)
		}
	}
	// A link planted in the store doesn't lead out of it.
	testcheck.NoErr(t, os.Symlink(outside, filepath.Join(dir, "LINK")))
	if err := s.Append("LINK", []model.Item{msg("a", "A")}, []string{""}); err == nil {
		t.Error("wrote through a link")
	}
	if files, _ := os.ReadDir(outside); len(files) != 0 {
		t.Errorf("wrote outside: %v", files)
	}
	list, err := s.List()
	testcheck.NoErr(t, err)
	if slices.ContainsFunc(list, func(c model.TranscriptCopy) bool { return c.Chat == "LINK" }) {
		t.Error("a link listed as a copy")
	}
}

func pending(it model.Item) bool { return it.Kind == model.Permission && it.Status == "pending" }

// picked is what of chat's copy want picks from its heads, read whole with
// Pick, each with the id of the item before it, as a chat that let its
// items go reads its copy and writes it back.
func picked(t *testing.T, s *Store, chat string, want func(model.Item) bool) (items []model.Item, after []string) {
	t.Helper()
	heads, err := s.Heads(chat)
	testcheck.NoErr(t, err)
	var pick, before []string
	prev := ""
	for _, h := range heads {
		if want(h) {
			pick, before = append(pick, h.ID), append(before, prev)
		}
		prev = h.ID
	}
	items, err = s.Pick(chat, pick)
	testcheck.NoErr(t, err)
	if len(items) != len(pick) {
		t.Fatalf("picked %s of %v", ids(items), pick)
	}
	return items, before
}

// Heads and Pick give the items picked as the copy has them now, whole;
// an item written again so it's no longer picked, or cut, isn't found.
func TestPickFromHeads(t *testing.T) {
	s, _ := open(t)
	img := model.Image{MimeType: "image/png", Data: []byte("png bytes")}
	ask := func(id, text string) model.Item {
		return model.Item{ID: id, Kind: model.Permission, Status: "pending", Text: text, Images: []model.Image{img}}
	}
	add(t, s, "C", "", msg("a", "A"), ask("p1", "P1"), msg("b", "B"), ask("p2", "P2"), ask("p3", "P3"), msg("c", "C"))
	answered := ask("p2", "P2")
	answered.Status = "answered"
	add(t, s, "C", "b", answered)
	testcheck.NoErr(t, s.Cut("C", "p3"))
	add(t, s, "C", "p2", ask("p4", "P4"))
	items, after := picked(t, s, "C", pending)
	if ids(items) != "p1=P1 p4=P4" || strings.Join(after, " ") != "a p2" {
		t.Fatalf("found %s after %q", ids(items), after)
	}
	if len(items[1].Images) != 1 || string(items[1].Images[0].Data) != "png bytes" {
		t.Errorf("images %+v", items[1].Images)
	}
	if heads, err := s.Heads("NONE"); heads != nil || err != nil {
		t.Errorf("a chat without a copy has heads %v, %v", heads, err)
	}
	if items, err := s.Pick("NONE", []string{"p1"}); items != nil || err != nil {
		t.Errorf("a chat without a copy picks %v, %v", items, err)
	}
}

// A look through a chat's copy for what it picks (its heads, then Pick)
// and an append writing it back changed cost what is picked, not the
// copy's size. Reading the copy for that once read a 30 MB copy whole and
// decoded all of it, about 110 MB allocated, and the write read it whole
// again to check its end; all of it held until the next collection.
func TestPickAndWriteBackReadLittle(t *testing.T) {
	s, dir := open(t)
	text := strings.Repeat("output of a tool call\n", 300) // about 6.6 KB
	var items []model.Item
	for i := range 4500 {
		items = append(items, model.Item{ID: "item-" + strconv.Itoa(i), Kind: model.ToolCall, Status: "completed", Text: text})
	}
	items[100] = model.Item{ID: "item-100", Kind: model.Permission, Status: "pending", Text: text}
	afters := make([]string, len(items))
	for i := 1; i < len(items); i++ {
		afters[i] = items[i-1].ID
	}
	testcheck.NoErr(t, s.Append("BIG", items, afters))
	s2 := reopen(t, dir) // the daemon's next start: the copy's end not yet checked
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	found, foundAfter := picked(t, s2, "BIG", pending)
	if len(found) != 1 || found[0].ID != "item-100" {
		t.Fatalf("found %s", ids(found))
	}
	found[0].Status = "cancelled"
	testcheck.NoErr(t, s2.Append("BIG", found, foundAfter))
	runtime.ReadMemStats(&after)
	// About 6 MB, the index of the copy's heads made on the way; 12 MB
	// with -race, which empties sync.Pool's (json's state for each line
	// made anew).
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 20<<20 {
		t.Errorf("the look and Append allocated %d MB for a 30 MB copy", alloc>>20)
	}
	if found, _ := picked(t, s2, "BIG", pending); len(found) != 0 {
		t.Errorf("still pending: %s", ids(found))
	}
}
