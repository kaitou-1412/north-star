package prep

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const fillDoc = "# Prep\n\n## 1. System Design\n\n### Q: Explain replication approaches. *(DDIA Ch6)*\n\n" +
	"> \"Leaders and followers. In my work, **[Your real example]**.\"\n\n### Q: What is idempotency?\n\n> \"Same request twice, same effect. We used **[Your mechanism]**.\"\n\n" +
	"## 4. Resume Deep-Dives\n\n### 4.8 Observability\n\n**Q: You say 99.9% uptime — how did you measure it?** *(You will be asked this.)*\n\n" +
	"> \"We measured at **[ingress / Istio]** over 30 days.\"\n\n**Q: What did you alert on?**\n\n> \"Error rate and latency.\"\n"

func TestBlanksAndFillIn(t *testing.T) {
	d := Parse(fillDoc)
	b := Blanks(d)
	if len(b) != 3 {
		t.Fatalf("want 3 blanks, got %d: %+v", len(b), b)
	}
	up := b[2]
	if !strings.Contains(up.Title, "99.9% uptime") || up.Placeholders[0] != "[ingress / Istio]" {
		t.Fatalf("uptime blank: %+v", up)
	}
	out, err := FillIn(fillDoc, up.Title, up.Placeholders[0], "the Istio ingress, as non-5xx requests")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(fillDoc, "**[ingress / Istio]**", "the Istio ingress, as non-5xx requests", 1)
	if out != want {
		t.Fatalf("only the placeholder should change:\n%s", out)
	}
	if len(Blanks(Parse(out))) != 2 {
		t.Error("the filled question should leave the list")
	}
	// The same placeholder text in another question is not touched.
	out2, err := FillIn(fillDoc, b[1].Title, "[Your mechanism]", "an idempotency key table")
	if err != nil || !strings.Contains(out2, "**[Your real example]**") || strings.Contains(out2, "**[Your mechanism]**") {
		t.Fatalf("idempotency fill: %v\n%s", err, out2)
	}
	if _, err := FillIn(out, up.Title, up.Placeholders[0], "again"); !errors.Is(err, ErrBlankGone) {
		t.Errorf("filling twice: want ErrBlankGone, got %v", err)
	}
	if _, err := FillIn(fillDoc, up.Title, up.Placeholders[0], "   "); err == nil {
		t.Error("empty text should be refused")
	}
}

func TestRealPrepFileBlanks(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("HOME") + "/Developer/General/interview-prep-qa.md")
	if err != nil {
		t.Skip("prep file not on this machine")
	}
	blanks := Blanks(Parse(string(b)))
	t.Logf("%d questions with blanks", len(blanks))
	for _, bl := range blanks {
		if _, err := FillIn(string(b), bl.Title, bl.Placeholders[0], "x"); err != nil {
			t.Errorf("can't locate %q (%s) in the file: %v", bl.Title, bl.ID, err)
		}
	}
}
