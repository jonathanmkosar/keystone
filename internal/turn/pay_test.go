package turn

import (
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tools/approval"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
)

// A payment's approval card says why it asks in its own sentence (decision
// 1022), and only a payment's does.
func TestAPaymentAsksWithItsOwnSentence(t *testing.T) {
	if got := whyAsk(browser.PayName, approval.ReasonOthers, "", false, true); got != WhyPay {
		t.Errorf("a payment's card says %q", got)
	}
	if got := whyAsk("send_email", approval.ReasonOthers, "", false, true); got == WhyPay {
		t.Errorf("an email's card says the payment's sentence")
	}
}
