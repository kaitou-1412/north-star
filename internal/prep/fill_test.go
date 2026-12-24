package prep

import (
	"strings"
	"testing"
)

const fillDoc = "# Prep\n\n## 1. System Design\n\n### Q: Explain replication approaches. *(DDIA Ch6)*\n\n" +
	"> \"Leaders and followers. In my work, **[Your real example]**.\"\n\n### Q: What is idempotency?\n\n> \"Same request twice, same effect. We used **[Your mechanism]**.\"\n\n" +
	"## 4. Resume Deep-Dives\n\n### 4.8 Observability\n\n**Q: You say 99.9% uptime — how did you measure it?** *(You will be asked this.)*\n\n" +
	"> \"We measured at **[ingress / Istio]** over 30 days.\"\n\n**Q: What did you alert on?**\n\n> \"Error rate and latency.\"\n"

func TestBlanks(t *testing.T) {
	d := Parse(fillDoc)
	b := Blanks(d)
	if len(b) != 3 {
		t.Fatalf("want 3 blanks, got %d: %+v", len(b), b)
	}
	up := b[2]
	if !strings.Contains(up.Title, "99.9% uptime") || up.Placeholders[0] != "[ingress / Istio]" {
		t.Fatalf("uptime blank: %+v", up)
	}
}
