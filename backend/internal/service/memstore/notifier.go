package memstore

import "sync"

type SentEmail struct{ To, Kind, Detail string }

type Notifier struct {
	mu   sync.Mutex
	Sent []SentEmail
	// FailEmailConfirmation, se não nulo, faz EmailConfirmation falhar sem registrar envio.
	FailEmailConfirmation error
}

func NewNotifier() *Notifier { return &Notifier{} }

func (n *Notifier) record(to, kind, detail string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Sent = append(n.Sent, SentEmail{To: to, Kind: kind, Detail: detail})
	return nil
}

func (n *Notifier) ListingRemoved(to, title, reason string) error {
	return n.record(to, "listing_removed", title+" | "+reason)
}
func (n *Notifier) ListingExpiringSoon(to, title, renewURL string) error {
	return n.record(to, "listing_expiring", title+" | "+renewURL)
}
func (n *Notifier) EmailConfirmation(to, _, confirmURL string) error {
	n.mu.Lock()
	fail := n.FailEmailConfirmation
	n.mu.Unlock()
	if fail != nil {
		return fail
	}
	return n.record(to, "email_confirmation", confirmURL)
}
func (n *Notifier) PasswordReset(to, _, resetURL string) error {
	return n.record(to, "password_reset", resetURL)
}
func (n *Notifier) EmailChangeConfirmation(to, _, confirmURL string) error {
	return n.record(to, "email_change", confirmURL)
}
func (n *Notifier) EmailChangeNotice(to, _ string) error {
	return n.record(to, "email_change_notice", "")
}
func (n *Notifier) AccountSuspended(to, _ string) error {
	return n.record(to, "account_suspended", "")
}
func (n *Notifier) AccountReactivated(to, _ string) error {
	return n.record(to, "account_reactivated", "")
}
func (n *Notifier) AccountDeleted(to, _ string) error {
	return n.record(to, "account_deleted", "")
}
