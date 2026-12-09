package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func editInput() service.ListingInput {
	return service.ListingInput{
		Title: "  Bicicleta aro 26  ", Description: " revisada ", Category: domain.CategoryService, Price: ptr(80.0),
		ContactPhone: ptr("1133334444"), ContactWhatsApp: ptr("  "), ContactVisibility: domain.ContactNeighborhoodOnly,
	}
}

func TestUpdate_ReplacesEditableFields(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)

	got, err := f.svc.Update(ctx, owner, l.ID, editInput())

	require.NoError(t, err)
	assert.Equal(t, "Bicicleta aro 26", got.Title, "normalizado como na criação")
	assert.Equal(t, "revisada", got.Description)
	assert.Equal(t, domain.CategoryService, got.Category)
	assert.Equal(t, 80.0, *got.Price)
	assert.Equal(t, "1133334444", *got.ContactPhone)
	assert.Nil(t, got.ContactWhatsApp, "WhatsApp em branco é removido")
	assert.Equal(t, domain.ContactNeighborhoodOnly, got.ContactVisibility)
	require.NotNil(t, got.NeighborhoodName, "devolve o anúncio relido, com o nome do bairro")
	assert.Equal(t, hoodCecap, *got.NeighborhoodName)

	detail, err := f.svc.Get(ctx, l.ID, &owner)
	require.NoError(t, err)
	assert.Equal(t, "Bicicleta aro 26", detail.Title, "o detalhe mostra os valores novos")
	assert.Equal(t, domain.CategoryService, detail.Category)
}

func TestUpdate_UsesCreateValidation(t *testing.T) {
	cases := map[string]struct {
		mutate func(*service.ListingInput)
		field  string
	}{
		"venda sem preço":       {func(in *service.ListingInput) { in.Price = nil }, "price"},
		"título curto":          {func(in *service.ListingInput) { in.Title = "ab" }, "title"},
		"categoria inválida":    {func(in *service.ListingInput) { in.Category = "troca" }, "category"},
		"sem contato":           {func(in *service.ListingInput) { in.ContactWhatsApp = nil }, "contact"},
		"visibilidade inválida": {func(in *service.ListingInput) { in.ContactVisibility = "amigos" }, "contact_visibility"},
		"preço acima do limite": {func(in *service.ListingInput) { in.Price = ptr(1e15) }, "price"},
		"aluguel sem preço":     {func(in *service.ListingInput) { *in = rentInput(); in.Price = nil }, "price"},
		"aluguel sem período":   {func(in *service.ListingInput) { *in = rentInput(); in.Period = nil }, "period"},
		"aluguel por ano":       {func(in *service.ListingInput) { *in = rentInput(); in.Period = ptr(domain.PricePeriod("year")) }, "period"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			ctx := context.Background()
			owner := f.user(t)
			l, err := f.svc.Create(ctx, owner, saleInput())
			require.NoError(t, err)
			in := saleInput()
			tc.mutate(&in)

			_, err = f.svc.Update(ctx, owner, l.ID, in)

			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, tc.field, verr.Field)
			stored, _ := f.listings.GetByID(ctx, l.ID)
			assert.Equal(t, "Bicicleta aro 29", stored.Title, "nada é gravado")
		})
	}
}

func TestUpdate_GiveawayDropsPrice(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	in := saleInput()
	in.Category = domain.CategoryGiveaway

	got, err := f.svc.Update(ctx, owner, l.ID, in)

	require.NoError(t, err)
	assert.Nil(t, got.Price)
}

// Editar um aluguel grava o período que veio: o mesmo fica, um novo troca.
func TestUpdate_RentKeepsOrChangesPeriod(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, rentInput())
	require.NoError(t, err)

	in := rentInput()
	in.Title = "Furadeira com maleta"
	got, err := f.svc.Update(ctx, owner, l.ID, in)
	require.NoError(t, err)
	assert.Equal(t, "Furadeira com maleta", got.Title)
	require.NotNil(t, got.Period)
	assert.Equal(t, domain.PeriodDay, *got.Period, "o período continua")

	in.Price, in.Period = ptr(150.0), ptr(domain.PeriodWeek)
	got, err = f.svc.Update(ctx, owner, l.ID, in)
	require.NoError(t, err)
	assert.Equal(t, 150.0, *got.Price)
	require.NotNil(t, got.Period)
	assert.Equal(t, domain.PeriodWeek, *got.Period)
	stored, _ := f.listings.GetByID(ctx, l.ID)
	require.NotNil(t, stored.Period)
	assert.Equal(t, domain.PeriodWeek, *stored.Period, "gravado, não só devolvido")
}

// De aluguel para venda, o período sai; de venda para aluguel, ele entra.
func TestUpdate_SwitchingBetweenRentAndSaleSetsPeriod(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, rentInput())
	require.NoError(t, err)

	sale := saleInput()
	sale.Period = ptr(domain.PeriodMonth)
	got, err := f.svc.Update(ctx, owner, l.ID, sale)
	require.NoError(t, err)
	assert.Equal(t, domain.CategorySale, got.Category)
	assert.Nil(t, got.Period, "venda não tem período")
	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Nil(t, stored.Period)

	got, err = f.svc.Update(ctx, owner, l.ID, rentInput())
	require.NoError(t, err)
	assert.Equal(t, domain.CategoryRent, got.Category)
	require.NotNil(t, got.Period)
	assert.Equal(t, domain.PeriodDay, *got.Period)
}

func TestUpdate_OtherUserIsForbidden(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, intruder := f.user(t), f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	_, err := f.svc.Update(ctx, intruder, l.ID, editInput())

	assert.ErrorIs(t, err, service.ErrForbidden)
	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Equal(t, "Bicicleta aro 29", stored.Title)
}

func TestUpdate_IncompleteProfileIsRefused(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userWith(t, hoodMiriam, func(u *domain.User) { u.EmailConfirmedAt, u.Phone = &t0, "" })
	old := testListing(owner)
	require.NoError(t, f.listings.Create(ctx, old))

	_, err := f.svc.Update(ctx, owner, old.ID, editInput())

	var perr *service.PublishNotAllowedError
	require.ErrorAs(t, err, &perr)
	assert.Equal(t, service.PhoneToPublish, perr.Message)
	stored, _ := f.listings.GetByID(ctx, old.ID)
	assert.Equal(t, "Anúncio antigo", stored.Title)
}

// Editar não mexe em status, prazo, aviso de expiração, bairro nem fotos; vale também
// para anúncio vendido ou expirado.
func TestUpdate_KeepsStatusExpiryNeighborhoodAndPhotos(t *testing.T) {
	for _, status := range []domain.ListingStatus{domain.ListingActive, domain.ListingPaused, domain.ListingSold, domain.ListingExpired} {
		t.Run(string(status), func(t *testing.T) {
			f := newListingFixture(t)
			ctx := context.Background()
			owner := f.userIn(t, hoodBarros)
			l, err := f.svc.Create(ctx, owner, saleInput())
			require.NoError(t, err)
			l, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
			require.NoError(t, err)
			l.Status, l.ExpiryNotifiedAt = status, ptr(t0)
			require.NoError(t, f.listings.Update(ctx, l))
			// O dono mudou de bairro depois de publicar: o anúncio continua no antigo.
			f.users.Edit(owner, func(u *domain.User) {
				h, _ := f.hoods.Ensure(ctx, domain.Neighborhood{Name: hoodMiriam, City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
				u.NeighborhoodID = &h.ID
			})
			*f.clock = t0.Add(10 * 24 * time.Hour)

			got, err := f.svc.Update(ctx, owner, l.ID, editInput())

			require.NoError(t, err)
			assert.Equal(t, status, got.Status)
			assert.Equal(t, l.ExpiresAt, got.ExpiresAt)
			assert.Equal(t, l.ExpiryNotifiedAt, got.ExpiryNotifiedAt)
			assert.Equal(t, l.NeighborhoodID, got.NeighborhoodID)
			assert.Equal(t, hoodBarros, *got.NeighborhoodName)
			assert.Equal(t, l.Photos, got.Photos)
			assert.Equal(t, l.CreatedAt, got.CreatedAt)
		})
	}
}

func TestUpdate_UnknownListingIsNotFound(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.Update(context.Background(), f.user(t), uuid.New(), editInput())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// keyOf tira o prefixo do memstore.Files de uma URL de foto.
func keyOf(url string) string { return strings.TrimPrefix(url, "http://files.test/") }

func TestRemovePhoto_RemovesFromListingAndStorage(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes), photo(pngBytes)})
	require.NoError(t, err)
	removed, kept := l.Photos[1], []string{l.Photos[0], l.Photos[2]}

	got, err := f.svc.RemovePhoto(ctx, owner, l.ID, 1, "")

	require.NoError(t, err)
	assert.Equal(t, kept, got.Photos)
	assert.False(t, f.files.Has(keyOf(removed)), "o arquivo sai do armazenamento")
	assert.True(t, f.files.Has(keyOf(kept[0])))
	assert.True(t, f.files.Has(keyOf(kept[1])))
	stored, _ := f.svc.Get(ctx, l.ID, &owner)
	assert.Equal(t, kept, stored.Photos, "a remoção é gravada")
	require.NotNil(t, got.NeighborhoodName)
}

func TestRemovePhoto_InvalidIndex(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)

	for _, n := range []int{-1, 1, 99} {
		_, err := f.svc.RemovePhoto(ctx, owner, l.ID, n, "")
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, n)
		assert.Equal(t, "photo", verr.Field)
	}
	assert.Len(t, f.files.Keys(), 1)
}

func TestRemovePhoto_OtherUserIsForbidden(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, intruder := f.user(t), f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)

	_, err = f.svc.RemovePhoto(ctx, intruder, l.ID, 0, "")

	assert.ErrorIs(t, err, service.ErrForbidden)
	assert.Len(t, f.files.Keys(), 1)
}

// Remover foto não exige cadastro completo e vale em qualquer status, como pausar ou apagar.
func TestRemovePhoto_AllowedWithIncompleteProfileInAnyStatus(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userWith(t, hoodMiriam, func(u *domain.User) { u.EmailConfirmedAt, u.Phone = &t0, "" })
	old := testListing(owner)
	old.Status = domain.ListingSold
	require.NoError(t, f.files.Put(ctx, "listings/"+old.ID.String()+"/a.png", strings.NewReader("x"), "image/png"))
	old.Photos = []string{f.files.PublicURL("listings/" + old.ID.String() + "/a.png")}
	require.NoError(t, f.listings.Create(ctx, old))

	got, err := f.svc.RemovePhoto(ctx, owner, old.ID, 0, "")

	require.NoError(t, err)
	assert.Empty(t, got.Photos)
	assert.Empty(t, f.files.Keys())
}

func TestRemovePhoto_ThenCanAddUpToSixAgain(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	six := make([]service.PhotoUpload, service.MaxPhotos)
	for i := range six {
		six[i] = photo(pngBytes)
	}
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, six)
	require.NoError(t, err)
	_, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.Error(t, err, "cheio")

	_, err = f.svc.RemovePhoto(ctx, owner, l.ID, 0, "")
	require.NoError(t, err)
	got, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(jpegBytes)})

	require.NoError(t, err)
	assert.Len(t, got.Photos, service.MaxPhotos)
	_, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr, "o limite continua 6")
}

// failingDelete é um FileStore cujo Delete sempre falha.
type failingDelete struct{ *memstore.Files }

func (failingDelete) Delete(context.Context, string) error { return errors.New("s3 fora do ar") }

// Se apagar o arquivo falhar, a foto já saiu do anúncio: um arquivo órfão é o mal menor.
func TestRemovePhoto_StorageFailureStillRemovesFromListing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc := service.NewListingService(service.ListingDeps{
		Listings: f.listings, Users: f.users, Files: failingDelete{f.files},
	})

	got, err := svc.RemovePhoto(ctx, owner, l.ID, 0, "")

	require.NoError(t, err)
	assert.Empty(t, got.Photos)
	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Empty(t, stored.Photos, "o anúncio não aponta para a foto removida")
}

// Foto cuja URL não é do armazenamento (ou é de outro anúncio) só sai do anúncio: nenhum
// arquivo é apagado.
func TestRemovePhoto_ForeignURLOnlyLeavesListing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	other := testListing(owner)
	otherKey := "listings/" + other.ID.String() + "/b.png"
	require.NoError(t, f.files.Put(ctx, otherKey, strings.NewReader("x"), "image/png"))
	l := testListing(owner)
	l.Photos = []string{"https://outro.site/foto.png", f.files.PublicURL(otherKey)}
	require.NoError(t, f.listings.Create(ctx, l))

	_, err := f.svc.RemovePhoto(ctx, owner, l.ID, 1, "")
	require.NoError(t, err)
	got, err := f.svc.RemovePhoto(ctx, owner, l.ID, 0, "")
	require.NoError(t, err)

	assert.Empty(t, got.Photos)
	assert.True(t, f.files.Has(otherKey), "arquivo de outro anúncio não é apagado")
}

func TestRemovePhoto_WithoutStorageIsUnavailable(t *testing.T) {
	users := memstore.NewUsers()
	svc := service.NewListingService(service.ListingDeps{Listings: memstore.NewListings(users), Users: users})
	_, err := svc.RemovePhoto(context.Background(), uuid.New(), uuid.New(), 0, "")
	assert.ErrorIs(t, err, service.ErrStorageUnavailable)
}

// Tela desatualizada ou duplo clique: a URL mandada junto do índice não confere, e nada
// é apagado.
func TestRemovePhoto_StaleIndexIsRefused(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})
	require.NoError(t, err)
	first, second := l.Photos[0], l.Photos[1]

	_, err = f.svc.RemovePhoto(ctx, owner, l.ID, 0, first)
	require.NoError(t, err, "a URL confere")
	_, err = f.svc.RemovePhoto(ctx, owner, l.ID, 0, first)

	assert.ErrorIs(t, err, service.ErrPhotosChanged, "o segundo clique não apaga a outra foto")
	assert.Equal(t, "As fotos do anúncio mudaram; recarregue a página", service.ErrPhotosChanged.Error())
	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Equal(t, []string{second}, stored.Photos)
	assert.True(t, f.files.Has(keyOf(second)))

	// A tela desatualizada aponta para o último índice, que já não existe.
	_, err = f.svc.RemovePhoto(ctx, owner, l.ID, 1, second)
	assert.ErrorIs(t, err, service.ErrPhotosChanged)
	stored, _ = f.listings.GetByID(ctx, l.ID)
	assert.Equal(t, []string{second}, stored.Photos)
}

// failingRemove é um ListingStore cuja remoção de foto falha.
type failingRemove struct{ *memstore.Listings }

func (failingRemove) RemovePhoto(context.Context, uuid.UUID, string) (bool, error) {
	return false, errors.New("banco fora do ar")
}

// Se gravar o anúncio falhar, o arquivo não é apagado: o anúncio continua com a foto e a
// foto continua existindo.
func TestRemovePhoto_RepositoryFailureKeepsFile(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc := service.NewListingService(service.ListingDeps{Listings: failingRemove{f.listings}, Users: f.users, Files: f.files})

	_, err = svc.RemovePhoto(ctx, owner, l.ID, 0, "")

	require.Error(t, err)
	assert.True(t, f.files.Has(keyOf(l.Photos[0])), "o arquivo fica")
}

// failingAppend é um ListingStore cujo append de fotos falha.
type failingAppend struct{ *memstore.Listings }

func (failingAppend) AppendPhotos(context.Context, uuid.UUID, []string, int) (bool, error) {
	return false, errors.New("banco fora do ar")
}

// Se gravar as fotos falhar, os arquivos enviados não ficam órfãos no armazenamento.
func TestAddPhotos_RepositoryFailureDiscardsFiles(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	svc := service.NewListingService(service.ListingDeps{Listings: failingAppend{f.listings}, Users: f.users, Files: f.files})

	_, err := svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})

	require.Error(t, err)
	assert.Empty(t, f.files.Keys())
}

// deletedDuringAppend apaga o anúncio antes do append, como outra requisição faria.
type deletedDuringAppend struct{ *memstore.Listings }

func (d deletedDuringAppend) AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	_ = d.Listings.Delete(ctx, id)
	return d.Listings.AppendPhotos(ctx, id, urls, max)
}

// Anúncio apagado no meio do envio é 404, não o limite de fotos, e os arquivos saem.
func TestAddPhotos_ListingDeletedMidwayIsNotFound(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	svc := service.NewListingService(service.ListingDeps{Listings: deletedDuringAppend{f.listings}, Users: f.users, Files: f.files})

	_, err := svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})

	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Empty(t, f.files.Keys())
}

// canceledDelete é um FileStore que falha no Delete se o contexto foi cancelado, como o S3.
type canceledDelete struct{ *memstore.Files }

func (c canceledDelete) Delete(ctx context.Context, key string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return c.Files.Delete(ctx, key)
}

// Quem fecha a tela logo depois de remover (requisição cancelada) não deixa o arquivo órfão.
func TestRemovePhoto_CanceledRequestStillDeletesFile(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc := service.NewListingService(service.ListingDeps{Listings: f.listings, Users: f.users, Files: canceledDelete{f.files}})
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, _ = svc.RemovePhoto(canceled, owner, l.ID, 0, "")

	assert.False(t, f.files.Has(keyOf(l.Photos[0])))
}

// racingListings roda during uma vez, logo depois da primeira leitura do anúncio: simula
// outra requisição mudando o anúncio entre a leitura e a gravação do serviço.
type racingListings struct {
	*memstore.Listings
	during func()
}

func (r *racingListings) GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error) {
	l, err := r.Listings.GetByID(ctx, id)
	if r.during != nil {
		during := r.during
		r.during = nil
		during()
	}
	return l, err
}

func (f *listingFixture) racing(during func()) (*service.ListingService, *racingListings) {
	store := &racingListings{Listings: f.listings, during: during}
	return service.NewListingService(service.ListingDeps{Listings: store, Users: f.users, Files: f.files}), store
}

func TestUpdate_DoesNotUndoConcurrentChanges(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})
	require.NoError(t, err)
	svc, _ := f.racing(func() {
		_, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
		require.NoError(t, err)
		_, err = f.svc.RemovePhoto(ctx, owner, l.ID, 0, "")
		require.NoError(t, err)
	})

	got, err := svc.Update(ctx, owner, l.ID, editInput())

	require.NoError(t, err)
	assert.Equal(t, "Bicicleta aro 26", got.Title)
	assert.Equal(t, domain.ListingPaused, got.Status, "a pausa no meio fica")
	assert.Equal(t, []string{l.Photos[1]}, got.Photos, "a foto removida no meio não volta")
}

// Duas remoções da mesma foto ao mesmo tempo: a que perde não apaga nada e devolve o
// anúncio atual.
func TestRemovePhoto_ConcurrentRemovalDeletesOnlyOnce(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})
	require.NoError(t, err)
	target := l.Photos[0]
	svc, _ := f.racing(func() {
		// A outra requisição tira a foto do anúncio; o arquivo ainda não foi apagado por ela.
		changed, err := f.listings.RemovePhoto(ctx, l.ID, target)
		require.NoError(t, err)
		require.True(t, changed)
	})

	got, err := svc.RemovePhoto(ctx, owner, l.ID, 0, target)

	require.NoError(t, err, "a foto já saiu: o pedido está atendido")
	assert.Equal(t, []string{l.Photos[1]}, got.Photos, "devolve o anúncio atual")
	assert.True(t, f.files.Has(keyOf(target)), "quem não mudou a linha não apaga o arquivo")
}

// Uma remoção no meio do envio de fotos não é desfeita pelo envio.
func TestAddPhotos_DoesNotResurrectConcurrentlyRemovedPhoto(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc, _ := f.racing(func() {
		_, err := f.svc.RemovePhoto(ctx, owner, l.ID, 0, "")
		require.NoError(t, err)
	})

	got, err := svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(jpegBytes)})

	require.NoError(t, err)
	require.Len(t, got.Photos, 1)
	assert.NotEqual(t, l.Photos[0], got.Photos[0])
	assert.Regexp(t, `\.jpg$`, got.Photos[0])
}

// Dois envios ao mesmo tempo não passam de 6: o que chega depois é recusado e os arquivos
// que ele enviou são apagados.
func TestAddPhotos_ConcurrentUploadsKeepLimit(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	svc, _ := f.racing(func() {
		five := make([]service.PhotoUpload, 5)
		for i := range five {
			five[i] = photo(pngBytes)
		}
		_, err := f.svc.AddPhotos(ctx, owner, l.ID, five)
		require.NoError(t, err)
	})

	_, err := svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(jpegBytes), photo(jpegBytes)})

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "photos", verr.Field)
	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Len(t, stored.Photos, 5)
	assert.Len(t, f.files.Keys(), 5, "os arquivos do envio recusado são apagados")
}

// Renovar, pausar, reativar ou marcar como vendido com uma remoção de foto (ou uma
// edição) no meio não desfaz a remoção.
func TestStatusChanges_DoNotUndoConcurrentPhotoRemoval(t *testing.T) {
	cases := map[string]struct {
		before domain.ListingStatus
		act    func(svc *service.ListingService, owner, id uuid.UUID) (domain.Listing, error)
		want   domain.ListingStatus
	}{
		"renovar": {domain.ListingExpired, func(svc *service.ListingService, owner, id uuid.UUID) (domain.Listing, error) {
			return svc.Renew(context.Background(), owner, id)
		}, domain.ListingActive},
		"pausar": {domain.ListingActive, func(svc *service.ListingService, owner, id uuid.UUID) (domain.Listing, error) {
			return svc.SetStatus(context.Background(), owner, id, domain.ListingPaused)
		}, domain.ListingPaused},
		"reativar": {domain.ListingPaused, func(svc *service.ListingService, owner, id uuid.UUID) (domain.Listing, error) {
			return svc.SetStatus(context.Background(), owner, id, domain.ListingActive)
		}, domain.ListingActive},
		"vender": {domain.ListingActive, func(svc *service.ListingService, owner, id uuid.UUID) (domain.Listing, error) {
			return svc.SetStatus(context.Background(), owner, id, domain.ListingSold)
		}, domain.ListingSold},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			ctx := context.Background()
			owner := f.user(t)
			l, _ := f.svc.Create(ctx, owner, saleInput())
			l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})
			require.NoError(t, err)
			l.Status = tc.before
			require.NoError(t, f.listings.Update(ctx, l))
			removed, kept := l.Photos[0], l.Photos[1]
			svc, _ := f.racing(func() {
				_, err := f.svc.RemovePhoto(ctx, owner, l.ID, 0, removed)
				require.NoError(t, err)
				_, err = f.svc.Update(ctx, owner, l.ID, editInput())
				require.NoError(t, err)
			})

			got, err := tc.act(svc, owner, l.ID)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Status)
			stored, _ := f.listings.GetByID(ctx, l.ID)
			assert.Equal(t, tc.want, stored.Status)
			assert.Equal(t, []string{kept}, stored.Photos, "a foto removida no meio não volta")
			assert.Equal(t, "Bicicleta aro 26", stored.Title, "a edição no meio não é desfeita")
			assert.False(t, f.files.Has(keyOf(removed)))
		})
	}
}

// --- Trocar uma foto (ajuste de foto já publicada) ---

func TestReplacePhoto_KeepsPositionAndDeletesOldFile(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes)})
	require.NoError(t, err)
	old := l.Photos[1]

	got, err := f.svc.ReplacePhoto(ctx, owner, l.ID, 1, old, photo(jpegBytes))

	require.NoError(t, err)
	require.Len(t, got.Photos, 3)
	assert.Equal(t, l.Photos[0], got.Photos[0])
	assert.Equal(t, l.Photos[2], got.Photos[2])
	assert.NotEqual(t, old, got.Photos[1], "a foto nova fica no mesmo lugar, com outra URL")
	assert.True(t, f.files.Has(keyOf(got.Photos[1])))
	assert.False(t, f.files.Has(keyOf(old)), "o arquivo antigo sai do armazenamento")
	assert.Len(t, f.files.Keys(), 3)
}

// Com o anúncio cheio (6 fotos) a troca funciona: o total não muda.
func TestReplacePhoto_WorksWithSixPhotos(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	six := []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes), photo(pngBytes), photo(pngBytes), photo(pngBytes)}
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, six)
	require.NoError(t, err)

	got, err := f.svc.ReplacePhoto(ctx, owner, l.ID, 5, l.Photos[5], photo(jpegBytes))

	require.NoError(t, err)
	assert.Len(t, got.Photos, 6)
}

func TestReplacePhoto_RefusalsChangeNothing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	other := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(pngBytes)})
	require.NoError(t, err)

	_, err = f.svc.ReplacePhoto(ctx, other, l.ID, 0, l.Photos[0], photo(jpegBytes))
	assert.ErrorIs(t, err, service.ErrForbidden)

	for _, n := range []int{-1, 2, 99} {
		_, err := f.svc.ReplacePhoto(ctx, owner, l.ID, n, "", photo(jpegBytes))
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, n)
		assert.Equal(t, "photo", verr.Field)
	}

	_, err = f.svc.ReplacePhoto(ctx, owner, l.ID, 0, l.Photos[1], photo(jpegBytes))
	assert.ErrorIs(t, err, service.ErrPhotosChanged, "a URL não confere com a posição")

	_, err = f.svc.ReplacePhoto(ctx, owner, l.ID, 0, l.Photos[0], photo([]byte("não é imagem")))
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "photos", verr.Field)

	stored, _ := f.listings.GetByID(ctx, l.ID)
	assert.Equal(t, l.Photos, stored.Photos)
	assert.Len(t, f.files.Keys(), 2, "nenhum arquivo novo fica nem antigo sai")
}

// Trocar foto é como adicionar: exige cadastro completo.
func TestReplacePhoto_IncompleteProfileIsRefused(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	f.users.Edit(owner, func(u *domain.User) { u.EmailConfirmedAt = nil })

	_, err = f.svc.ReplacePhoto(ctx, owner, l.ID, 0, l.Photos[0], photo(jpegBytes))

	var perr *service.PublishNotAllowedError
	require.ErrorAs(t, err, &perr)
	assert.Equal(t, service.ConfirmEmailToPublish, perr.Message)
	assert.Len(t, f.files.Keys(), 1)
}

func TestReplacePhoto_WithoutStorageIsUnavailable(t *testing.T) {
	users := memstore.NewUsers()
	svc := service.NewListingService(service.ListingDeps{Listings: memstore.NewListings(users), Users: users})
	_, err := svc.ReplacePhoto(context.Background(), uuid.New(), uuid.New(), 0, "", photo(jpegBytes))
	assert.ErrorIs(t, err, service.ErrStorageUnavailable)
}

// removedDuringReplace tira a foto antiga antes da troca, como uma remoção ao mesmo tempo.
type removedDuringReplace struct{ *memstore.Listings }

func (r removedDuringReplace) ReplacePhoto(ctx context.Context, id uuid.UUID, old, url string) (bool, error) {
	_, _ = r.Listings.RemovePhoto(ctx, id, old)
	return r.Listings.ReplacePhoto(ctx, id, old, url)
}

// A foto saiu no meio da troca: 409, e o arquivo novo não fica órfão.
func TestReplacePhoto_ConcurrentRemovalIsConflictAndDiscardsNewFile(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc := service.NewListingService(service.ListingDeps{Listings: removedDuringReplace{f.listings}, Users: f.users, Files: f.files})

	_, err = svc.ReplacePhoto(ctx, owner, l.ID, 0, l.Photos[0], photo(jpegBytes))

	assert.ErrorIs(t, err, service.ErrPhotosChanged)
	assert.Len(t, f.files.Keys(), 1, "só o arquivo antigo, que a outra remoção não apagou")
	assert.True(t, f.files.Has(keyOf(l.Photos[0])))
}

// failingReplace é um ListingStore cuja troca de foto falha.
type failingReplace struct{ *memstore.Listings }

func (failingReplace) ReplacePhoto(context.Context, uuid.UUID, string, string) (bool, error) {
	return false, errors.New("banco fora do ar")
}

// Se gravar a troca falhar, a foto antiga fica e a nova sai do armazenamento.
func TestReplacePhoto_RepositoryFailureKeepsOldAndDiscardsNew(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	l, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)
	svc := service.NewListingService(service.ListingDeps{Listings: failingReplace{f.listings}, Users: f.users, Files: f.files})

	_, err = svc.ReplacePhoto(ctx, owner, l.ID, 0, l.Photos[0], photo(jpegBytes))

	require.Error(t, err)
	assert.Equal(t, []string{keyOf(l.Photos[0])}, f.files.Keys())
}
