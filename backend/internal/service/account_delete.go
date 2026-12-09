package service

import (
	"context"
	"errors"
	"strings"
	"sync"

	"example.com/cecap-marketplace/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

// deleteConfirmation é o texto que a pessoa digita para confirmar que quer apagar a conta.
const deleteConfirmation = "APAGAR"

// dummyHash gasta o tempo de um bcrypt quando a conta não existe (no login e ao apagar a
// conta), para a resposta não revelar, pela demora, quem tem cadastro. Gerado no primeiro
// uso, não ao carregar o pacote.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("sem-conta"), bcrypt.DefaultCost)
	return h
})

// DeleteAccount apaga a conta de email, a pedido da própria pessoa: confirma o texto
// (APAGAR, depois de aparado, conferido antes da senha: é barato e não revela nada) e a
// senha, apaga os dados no banco numa transação (UserStore.Delete) e, depois do commit,
// os arquivos das fotos e manda o e-mail de confirmação. Falha ao apagar um arquivo ou ao
// enviar o e-mail só vai para o log: o dado pessoal no banco tem prioridade, e a conta já
// foi apagada. E-mail sem conta e senha errada dão o mesmo ErrInvalidCredentials do login.
// A conta suspensa pode se apagar (a rota é pública, pois ela não consegue token); o último
// admin não (ErrLastAdminDelete).
func (s *AuthService) DeleteAccount(ctx context.Context, email, password, confirmation string) error {
	if strings.TrimSpace(confirmation) != deleteConfirmation {
		return invalid("confirmation", "Digite APAGAR para confirmar")
	}
	u, err := s.users.GetByEmail(ctx, NormalizeEmail(email))
	if errors.Is(err, repository.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return ErrInvalidCredentials
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return ErrInvalidCredentials
	}
	// Sem o cancelamento da requisição: se o cliente cair no COMMIT, o banco pode ter gravado
	// e o erro de contexto deixaria fotos e e-mail para trás.
	ctx = context.WithoutCancel(ctx)
	photos, err := s.users.Delete(ctx, u.ID)
	switch {
	case errors.Is(err, repository.ErrLastAdmin):
		return ErrLastAdminDelete
	case errors.Is(err, repository.ErrNotFound):
		return ErrInvalidCredentials // apagada entre a leitura e a exclusão
	case err != nil:
		return err
	}
	s.deletePhotoFiles(ctx, photos)
	if s.Notifier != nil {
		logNotify(s.Notifier.AccountDeleted(u.Email, u.Name), "conta apagada")
	}
	return nil
}

// deletePhotoFiles apaga os arquivos dos anúncios e dos destaques da conta apagada.
func (s *AuthService) deletePhotoFiles(ctx context.Context, urls []string) {
	if s.Files == nil {
		return
	}
	for _, url := range urls {
		deleteStoredFile(ctx, s.Files, url, "listings/", "apagar conta")
		deleteStoredFile(ctx, s.Files, url, "highlights/", "apagar conta")
	}
}
