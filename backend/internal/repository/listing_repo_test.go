package repository_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListingRepo_CreateAndGetByID(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "TV 50 polegadas")
	price := 800.0
	l.Category, l.Price = domain.CategorySale, &price

	require.NoError(t, repo.Create(ctx, l))
	got, err := repo.GetByID(ctx, l.ID)

	require.NoError(t, err)
	assert.Equal(t, "TV 50 polegadas", got.Title)
	assert.Equal(t, 800.0, *got.Price)
	assert.Nil(t, got.NeighborhoodID, "anúncio sem bairro continua válido (dados antigos)")
	assert.Nil(t, got.NeighborhoodName)
	assert.Nil(t, got.NeighborhoodKind, "sem bairro, o tipo é nulo")
	assert.Equal(t, []string{}, got.Photos)
	assert.Nil(t, got.Period, "venda não tem período")
}

// Aluguel grava e lê o período em todos os caminhos: criação, detalhe, lista filtrada por
// category=rent, edição completa e edição dos campos editáveis.
func TestListingRepo_RentPeriod(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	price, month := 800.0, domain.PeriodMonth
	rent := testutil.NewListing(owner, "Casa para temporada")
	rent.Category, rent.Price, rent.Period = domain.CategoryRent, &price, &month
	require.NoError(t, repo.Create(ctx, rent))
	sale := testutil.NewListing(owner, "Geladeira")
	sale.Category, sale.Price = domain.CategorySale, &price
	require.NoError(t, repo.Create(ctx, sale))

	got, err := repo.GetByID(ctx, rent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CategoryRent, got.Category)
	require.NotNil(t, got.Period)
	assert.Equal(t, domain.PeriodMonth, *got.Period)

	listed, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Category: domain.CategoryRent})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{rent.ID}, listingIDs(listed), "category=rent traz só o aluguel")
	require.NotNil(t, listed[0].Period)
	assert.Equal(t, domain.PeriodMonth, *listed[0].Period)

	week := domain.PeriodWeek
	got.Period = &week
	require.NoError(t, repo.UpdateDetails(ctx, got))
	got, err = repo.GetByID(ctx, rent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.PeriodWeek, *got.Period)

	day := domain.PeriodDay
	got.Period = &day
	require.NoError(t, repo.Update(ctx, got))
	got, err = repo.GetByID(ctx, rent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.PeriodDay, *got.Period)

	got.Category, got.Period = domain.CategorySale, nil
	require.NoError(t, repo.UpdateDetails(ctx, got))
	got, err = repo.GetByID(ctx, rent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CategorySale, got.Category)
	assert.Nil(t, got.Period, "de aluguel para venda, o período sai")
}

// O banco exige período no aluguel e recusa período nos outros tipos.
func TestListingRepo_PeriodOnlyWithRent(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	price, month := 800.0, domain.PeriodMonth

	rent := testutil.NewListing(owner, "Sem período")
	rent.Category, rent.Price = domain.CategoryRent, &price
	assert.Error(t, repo.Create(ctx, rent), "aluguel sem período")

	sale := testutil.NewListing(owner, "Venda com período")
	sale.Category, sale.Price, sale.Period = domain.CategorySale, &price, &month
	assert.Error(t, repo.Create(ctx, sale), "venda com período")
}

// Anúncio gravado antes da coluna (price_period nulo) é lido sem erro.
func TestListingRepo_OldListingWithoutPeriodReads(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	id := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, price, expires_at, contact_phone)
        VALUES ($1, $2, 'Bicicleta antiga', 'sale', 100, NOW() + INTERVAL '30 days', '11999990000')`, id, owner)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	assert.Nil(t, got.Period)
	listed, err := repo.List(ctx, repository.ListingFilter{UserID: &owner})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Nil(t, listed[0].Period)
}

func TestListingRepo_NeighborhoodName(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	var hoodID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM neighborhoods WHERE name = 'Vila Barros'`).Scan(&hoodID))
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Com bairro")
	l.NeighborhoodID = &hoodID

	require.NoError(t, repo.Create(ctx, l))
	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	require.NotNil(t, got.NeighborhoodName)
	assert.Equal(t, "Vila Barros", *got.NeighborhoodName)
	require.NotNil(t, got.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodBairro, *got.NeighborhoodKind)
	assert.Equal(t, hoodID, *got.NeighborhoodID)

	listed, err := repo.List(ctx, repository.ListingFilter{UserID: &l.UserID})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "Vila Barros", *listed[0].NeighborhoodName)
	require.NotNil(t, listed[0].NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodBairro, *listed[0].NeighborhoodKind)
}

// O bairro "cidade toda" vem com o tipo, para o app mostrar "Cunha (cidade toda)".
func TestListingRepo_WholeCityNeighborhoodKind(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	city, err := repository.NewNeighborhoodRepo(pool).Ensure(ctx,
		domain.Neighborhood{Name: "Cunha", City: "Cunha", State: "SP", Kind: domain.NeighborhoodCidade})
	require.NoError(t, err)
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Na cidade toda")
	l.NeighborhoodID = &city.ID

	require.NoError(t, repo.Create(ctx, l))
	got, err := repo.GetByID(ctx, l.ID)

	require.NoError(t, err)
	require.NotNil(t, got.NeighborhoodName)
	assert.Equal(t, "Cunha", *got.NeighborhoodName)
	require.NotNil(t, got.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodCidade, *got.NeighborhoodKind)
}

func TestListingRepo_StoresNeighborhoodOnlyVisibility(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Só do meu bairro")
	l.ContactVisibility = domain.ContactNeighborhoodOnly

	require.NoError(t, repo.Create(ctx, l))
	got, err := repo.GetByID(ctx, l.ID)

	require.NoError(t, err)
	assert.Equal(t, domain.ContactNeighborhoodOnly, got.ContactVisibility)
}

func TestListingRepo_ListFiltersByUserAndStatusNewestFirst(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)

	older := testutil.NewListing(owner, "antigo")
	older.CreatedAt = older.CreatedAt.Add(-time.Hour)
	newer := testutil.NewListing(owner, "novo")
	paused := testutil.NewListing(owner, "pausado")
	paused.Status = domain.ListingPaused
	for _, l := range []domain.Listing{older, newer, paused} {
		require.NoError(t, repo.Create(ctx, l))
	}

	active, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Status: domain.ListingActive})
	require.NoError(t, err)
	require.Len(t, active, 2)
	assert.Equal(t, "novo", active[0].Title)

	page, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Len(t, page, 1)
}

func TestListingRepo_UpdatePersistsExpiryAndStatus(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "renovável")
	require.NoError(t, repo.Create(ctx, l))

	l.Status = domain.ListingExpired
	l.ExpiresAt = l.ExpiresAt.Add(10 * 24 * time.Hour)
	l.Photos = []string{"http://x/1.jpg"}
	require.NoError(t, repo.Update(ctx, l))

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingExpired, got.Status)
	assert.WithinDuration(t, l.ExpiresAt, got.ExpiresAt, time.Second)
	assert.Equal(t, []string{"http://x/1.jpg"}, got.Photos)
}

// Editar o anúncio grava os campos editáveis e mantém status, prazo, aviso de expiração,
// bairro e data de criação.
func TestListingRepo_UpdateEditableFieldsKeepsTheRest(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	var hoodID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM neighborhoods WHERE name = 'Vila Barros'`).Scan(&hoodID))
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Sofá 3 lugares")
	l.NeighborhoodID = &hoodID
	l.Status = domain.ListingSold
	l.Photos = []string{"http://x/1.jpg"}
	require.NoError(t, repo.Create(ctx, l))
	notified := l.CreatedAt.Add(time.Hour)
	require.NoError(t, repo.MarkExpiryNotified(ctx, l.ID, notified))
	before, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)

	edited := before
	price, whats := 120.0, "11955554444"
	edited.Title, edited.Description, edited.Price = "Sofá 2 lugares", "pouco uso", &price
	edited.Category, edited.ContactPhone, edited.ContactWhatsApp = domain.CategorySale, nil, &whats
	edited.ContactVisibility = domain.ContactNeighborhoodOnly
	require.NoError(t, repo.Update(ctx, edited))

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, "Sofá 2 lugares", got.Title)
	assert.Equal(t, "pouco uso", got.Description)
	assert.Equal(t, 120.0, *got.Price)
	assert.Equal(t, domain.CategorySale, got.Category)
	assert.Nil(t, got.ContactPhone)
	assert.Equal(t, "11955554444", *got.ContactWhatsApp)
	assert.Equal(t, domain.ContactNeighborhoodOnly, got.ContactVisibility)
	assert.Equal(t, domain.ListingSold, got.Status)
	assert.WithinDuration(t, before.ExpiresAt, got.ExpiresAt, time.Microsecond)
	require.NotNil(t, got.ExpiryNotifiedAt)
	assert.WithinDuration(t, notified, *got.ExpiryNotifiedAt, time.Microsecond)
	assert.Equal(t, hoodID, *got.NeighborhoodID)
	assert.Equal(t, "Vila Barros", *got.NeighborhoodName)
	assert.Equal(t, []string{"http://x/1.jpg"}, got.Photos)
	assert.WithinDuration(t, before.CreatedAt, got.CreatedAt, time.Microsecond)
}

// UpdateDetails grava só os campos editáveis: um anúncio lido antes de uma pausa (ou de
// uma foto removida) não desfaz a mudança ao ser editado.
func TestListingRepo_UpdateDetailsTouchesOnlyEditableFields(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Sofá 3 lugares")
	l.Photos = []string{"http://x/1.jpg", "http://x/2.jpg"}
	require.NoError(t, repo.Create(ctx, l))
	stale := l

	paused := l
	paused.Status = domain.ListingPaused
	paused.ExpiresAt = l.ExpiresAt.Add(time.Hour)
	paused.Photos = []string{"http://x/2.jpg"}
	require.NoError(t, repo.Update(ctx, paused))

	price := 99.0
	stale.Title, stale.Description, stale.Price, stale.Category = "Sofá 2 lugares", "pouco uso", &price, domain.CategorySale
	stale.ContactPhone, stale.ContactWhatsApp, stale.ContactVisibility = nil, ptr("11955554444"), domain.ContactNeighborhoodOnly
	require.NoError(t, repo.UpdateDetails(ctx, stale))

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, "Sofá 2 lugares", got.Title)
	assert.Equal(t, "pouco uso", got.Description)
	assert.Equal(t, 99.0, *got.Price)
	assert.Equal(t, domain.CategorySale, got.Category)
	assert.Nil(t, got.ContactPhone)
	assert.Equal(t, "11955554444", *got.ContactWhatsApp)
	assert.Equal(t, domain.ContactNeighborhoodOnly, got.ContactVisibility)
	assert.Equal(t, domain.ListingPaused, got.Status, "a pausa no meio não é desfeita")
	assert.WithinDuration(t, paused.ExpiresAt, got.ExpiresAt, time.Microsecond)
	assert.Equal(t, []string{"http://x/2.jpg"}, got.Photos, "a foto removida no meio não volta")

	stale.ID = uuid.New()
	assert.ErrorIs(t, repo.UpdateDetails(ctx, stale), repository.ErrNotFound)
}

func TestListingRepo_RemovePhotoIsAtomic(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "fotos")
	l.Photos = []string{"http://x/1.jpg", "http://x/2.jpg", "http://x/3.jpg"}
	require.NoError(t, repo.Create(ctx, l))

	changed, err := repo.RemovePhoto(ctx, l.ID, "http://x/2.jpg")
	require.NoError(t, err)
	assert.True(t, changed)
	changed, err = repo.RemovePhoto(ctx, l.ID, "http://x/2.jpg")
	require.NoError(t, err)
	assert.False(t, changed, "a segunda remoção da mesma foto não muda a linha")
	changed, err = repo.RemovePhoto(ctx, uuid.New(), "http://x/1.jpg")
	require.NoError(t, err)
	assert.False(t, changed, "anúncio que não existe")

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"http://x/1.jpg", "http://x/3.jpg"}, got.Photos, "a ordem das outras é mantida")
}

func TestListingRepo_AppendPhotosRespectsLimit(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "fotos")
	l.Photos = []string{"http://x/1.jpg"}
	require.NoError(t, repo.Create(ctx, l))

	ok, err := repo.AppendPhotos(ctx, l.ID, []string{"http://x/2.jpg", "http://x/3.jpg"}, 3)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = repo.AppendPhotos(ctx, l.ID, []string{"http://x/4.jpg"}, 3)
	require.NoError(t, err)
	assert.False(t, ok, "passaria do limite")
	ok, err = repo.AppendPhotos(ctx, uuid.New(), []string{"http://x/5.jpg"}, 3)
	require.NoError(t, err)
	assert.False(t, ok, "anúncio que não existe")

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"http://x/1.jpg", "http://x/2.jpg", "http://x/3.jpg"}, got.Photos)
}

func ptr[T any](v T) *T { return &v }

// UpdateStatus grava só status, prazo e aviso de expiração: um anúncio lido antes de uma
// edição ou de uma foto removida não desfaz a mudança ao ser renovado ou pausado.
func TestListingRepo_UpdateStatusTouchesOnlyStatusAndExpiry(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Sofá 3 lugares")
	l.Photos = []string{"http://x/1.jpg", "http://x/2.jpg"}
	notified := l.CreatedAt.Add(time.Hour)
	require.NoError(t, repo.Create(ctx, l))
	require.NoError(t, repo.MarkExpiryNotified(ctx, l.ID, notified))
	stale, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)

	changed, err := repo.RemovePhoto(ctx, l.ID, "http://x/1.jpg")
	require.NoError(t, err)
	require.True(t, changed)
	edited := stale
	edited.Title = "Sofá 2 lugares"
	require.NoError(t, repo.UpdateDetails(ctx, edited))

	stale.Status = domain.ListingPaused
	stale.ExpiresAt = l.ExpiresAt.Add(48 * time.Hour)
	stale.ExpiryNotifiedAt = nil
	stale.Photos, stale.Title = []string{"http://x/1.jpg", "http://x/2.jpg"}, "Sofá 3 lugares"
	require.NoError(t, repo.UpdateStatus(ctx, stale, domain.ListingActive))

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, got.Status)
	assert.WithinDuration(t, stale.ExpiresAt, got.ExpiresAt, time.Microsecond)
	assert.Nil(t, got.ExpiryNotifiedAt)
	assert.Equal(t, []string{"http://x/2.jpg"}, got.Photos, "a foto removida no meio não volta")
	assert.Equal(t, "Sofá 2 lugares", got.Title, "a edição no meio não é desfeita")

	// Outra requisição já mudou o status (ex.: vendido): a escrita velha não o desfaz.
	sold := stale
	sold.Status = domain.ListingSold
	require.NoError(t, repo.UpdateStatus(ctx, sold, domain.ListingPaused))
	stale.Status = domain.ListingActive
	assert.ErrorIs(t, repo.UpdateStatus(ctx, stale, domain.ListingPaused), repository.ErrStatusChanged)
	got, err = repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingSold, got.Status)

	stale.ID = uuid.New()
	assert.ErrorIs(t, repo.UpdateStatus(ctx, stale, domain.ListingActive), repository.ErrNotFound)
}

func TestListingRepo_Delete(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "apagar")
	require.NoError(t, repo.Create(ctx, l))

	require.NoError(t, repo.Delete(ctx, l.ID))
	_, err := repo.GetByID(ctx, l.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.ErrorIs(t, repo.Delete(ctx, uuid.New()), repository.ErrNotFound)
}

func TestListingRepo_ExpireOldAndExpiringBetween(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	now := time.Now().Truncate(time.Microsecond)

	past := testutil.NewListing(owner, "vencido")
	past.ExpiresAt = now.Add(-time.Hour)
	soon := testutil.NewListing(owner, "vence em 2 dias")
	soon.ExpiresAt = now.Add(48 * time.Hour)
	warned := testutil.NewListing(owner, "já avisado")
	warned.ExpiresAt = now.Add(24 * time.Hour)
	later := testutil.NewListing(owner, "vence em 10 dias")
	later.ExpiresAt = now.Add(240 * time.Hour)
	for _, l := range []domain.Listing{past, soon, warned, later} {
		require.NoError(t, repo.Create(ctx, l))
	}
	require.NoError(t, repo.MarkExpiryNotified(ctx, warned.ID, now))

	n, err := repo.ExpireOld(ctx, now)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, int64(1))
	got, _ := repo.GetByID(ctx, past.ID)
	assert.Equal(t, domain.ListingExpired, got.Status)

	expiring, err := repo.ExpiringBetween(ctx, now, now.Add(72*time.Hour))
	require.NoError(t, err)
	ids := map[uuid.UUID]bool{}
	for _, l := range expiring {
		ids[l.ID] = true
	}
	assert.True(t, ids[soon.ID])
	assert.False(t, ids[warned.ID], "não avisa duas vezes")
	assert.False(t, ids[later.ID])
	assert.False(t, ids[past.ID])
}

// Filtro por bairros e "este bairro primeiro": os do bairro vêm antes, cada grupo do mais
// novo para o mais antigo, e a paginação não repete anúncio.
func TestListingRepo_ListByNeighborhoodsOwnFirst(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, repository.NewNeighborhoodRepo(pool), "Meu", "Vizinho", "Longe")
	mine, neighbor, far := ids[0], ids[1], ids[2]
	owner := testutil.SeedUser(t, pool)
	base := time.Now().Truncate(time.Microsecond)
	create := func(hood uuid.UUID, minutes int, status domain.ListingStatus) uuid.UUID {
		l := testutil.NewListing(owner, "Anúncio")
		l.NeighborhoodID, l.CreatedAt, l.Status = &hood, base.Add(time.Duration(minutes)*time.Minute), status
		require.NoError(t, repo.Create(ctx, l))
		return l.ID
	}
	mineOld := create(mine, 1, domain.ListingActive)
	mineNew := create(mine, 2, domain.ListingActive)
	create(mine, 9, domain.ListingPaused)
	nbOld := create(neighbor, 3, domain.ListingActive)
	nbNew := create(neighbor, 4, domain.ListingActive)
	create(far, 5, domain.ListingActive)

	f := repository.ListingFilter{Status: domain.ListingActive, NeighborhoodIDs: []uuid.UUID{mine, neighbor}}
	got, err := repo.List(ctx, f)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{nbNew, nbOld, mineNew, mineOld}, listingIDs(got), "sem preferência, só a data")

	f.NeighborhoodFirst = &mine
	got, err = repo.List(ctx, f)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{mineNew, mineOld, nbNew, nbOld}, listingIDs(got))

	var paged []uuid.UUID
	for offset := 0; offset < 4; offset += 3 {
		f.Limit, f.Offset = 3, offset
		page, err := repo.List(ctx, f)
		require.NoError(t, err)
		paged = append(paged, listingIDs(page)...)
	}
	assert.Equal(t, []uuid.UUID{mineNew, mineOld, nbNew, nbOld}, paged)

	only, err := repo.List(ctx, repository.ListingFilter{Status: domain.ListingActive, NeighborhoodIDs: []uuid.UUID{mine}})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{mineNew, mineOld}, listingIDs(only))
}

func listingIDs(ls []domain.Listing) []uuid.UUID {
	ids := make([]uuid.UUID, len(ls))
	for i, l := range ls {
		ids[i] = l.ID
	}
	return ids
}

// A busca casa cada palavra no título ou na descrição, sem acento e sem caixa; todas as
// palavras precisam aparecer, e % e _ são letras como as outras, não curingas.
func TestListingRepo_ListSearchWords(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	base := time.Now().Truncate(time.Microsecond)
	n := 0
	create := func(title, description string, status domain.ListingStatus) uuid.UUID {
		n++
		l := testutil.NewListing(owner, title)
		l.Description, l.Status, l.CreatedAt = description, status, base.Add(time.Duration(n)*time.Minute)
		require.NoError(t, repo.Create(ctx, l))
		return l.ID
	}
	cafe := create("Café especial moído", "", domain.ListingActive)
	bike := create("bicicleta infantil", "Aro 16, rodinhas", domain.ListingActive)
	bikeTitle := create("Bicicleta aro 29", "", domain.ListingActive)
	create("Bicicleta sem tamanho", "Pouco usada", domain.ListingActive)
	create("Bicicleta aro 26 pausada", "", domain.ListingPaused)
	create("Pneu aro 20", "", domain.ListingActive)
	discount := create("Tudo com 50% off", "", domain.ListingActive)
	underscore := create("Arquivo foto_1", "", domain.ListingActive)
	create("Arquivo foto 1", "", domain.ListingActive)

	search := func(words ...string) []uuid.UUID {
		t.Helper()
		got, err := repo.List(ctx, repository.ListingFilter{UserID: &owner, Status: domain.ListingActive, Words: words})
		require.NoError(t, err)
		return listingIDs(got)
	}

	assert.Equal(t, []uuid.UUID{cafe}, search("cafe"), "sem acento acha com acento")
	assert.Equal(t, []uuid.UUID{cafe}, search("CAFÉ"), "maiúscula com acento")
	assert.Equal(t, []uuid.UUID{bikeTitle, bike}, search("bicicleta", "aro"),
		"as duas palavras, no título ou separadas entre título e descrição; só ativos")
	assert.Equal(t, []uuid.UUID{bikeTitle, bike}, search("ARO", "BICICLETA"), "em qualquer ordem")
	assert.Empty(t, search("bicicleta", "patinete"), "uma palavra só não basta")
	assert.Equal(t, []uuid.UUID{discount}, search("50%"), "% é literal")
	assert.Empty(t, search("%"+"off"), "% não é curinga")
	assert.Equal(t, []uuid.UUID{underscore}, search("foto_1"), "_ é literal, não casa com espaço")
	assert.Len(t, search(), 8, "sem palavras, sem filtro de busca")
}

// A busca por texto vale para o aluguel como para qualquer categoria, e junto com o
// filtro category=rent.
func TestListingRepo_SearchFindsRent(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	month := domain.PeriodMonth

	rent := testutil.NewListing(owner, "Furadeira para alugar")
	rent.Category, rent.Price, rent.Period = domain.CategoryRent, ptr(800.0), &month
	require.NoError(t, repo.Create(ctx, rent))
	sale := testutil.NewListing(owner, "Furadeira usada")
	sale.Category, sale.Price = domain.CategorySale, ptr(150.0)
	require.NoError(t, repo.Create(ctx, sale))

	search := func(category domain.ListingCategory) []uuid.UUID {
		t.Helper()
		got, err := repo.List(ctx, repository.ListingFilter{
			UserID: &owner, Status: domain.ListingActive, Category: category, Words: []string{"furadeira"},
		})
		require.NoError(t, err)
		return listingIDs(got)
	}

	assert.ElementsMatch(t, []uuid.UUID{rent.ID, sale.ID}, search(""), "a busca acha o aluguel sem filtro de categoria")
	assert.Equal(t, []uuid.UUID{rent.ID}, search(domain.CategoryRent), "busca e category=rent juntas")
}

// A busca junto com bairros, "este bairro primeiro", categoria e paginação: os $n das
// palavras não se misturam com os dos outros filtros, e as páginas não repetem anúncio.
func TestListingRepo_ListSearchWithNeighborhoodsAndPaging(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, repository.NewNeighborhoodRepo(pool), "Meu", "Vizinho", "Longe")
	mine, neighbor, far := ids[0], ids[1], ids[2]
	owner := testutil.SeedUser(t, pool)
	base := time.Now().Truncate(time.Microsecond)
	create := func(hood uuid.UUID, minutes int, title string, cat domain.ListingCategory) uuid.UUID {
		l := testutil.NewListing(owner, title)
		l.NeighborhoodID, l.CreatedAt, l.Category = &hood, base.Add(time.Duration(minutes)*time.Minute), cat
		require.NoError(t, repo.Create(ctx, l))
		return l.ID
	}
	mineOld := create(mine, 1, "Bicicleta aro 20", domain.CategorySale)
	mineNew := create(mine, 2, "Bicicleta Aro 26", domain.CategorySale)
	create(mine, 3, "Bicicleta sem aro informado na descrição", domain.CategoryGiveaway)
	create(mine, 4, "Sofá", domain.CategorySale)
	nbOld := create(neighbor, 5, "bicicleta ARO 16", domain.CategorySale)
	nbNew := create(neighbor, 6, "Bicicléta aro 12", domain.CategorySale)
	create(far, 7, "Bicicleta aro 29", domain.CategorySale)

	f := repository.ListingFilter{
		Status: domain.ListingActive, Category: domain.CategorySale,
		NeighborhoodIDs: []uuid.UUID{mine, neighbor}, NeighborhoodFirst: &mine,
		Words: []string{"aro", "bicicleta"},
	}
	var paged []uuid.UUID
	for offset := 0; offset < 4; offset += 3 {
		f.Limit, f.Offset = 3, offset
		page, err := repo.List(ctx, f)
		require.NoError(t, err)
		paged = append(paged, listingIDs(page)...)
	}
	assert.Equal(t, []uuid.UUID{mineNew, mineOld, nbNew, nbOld}, paged,
		"do bairro primeiro, só a categoria e as palavras, sem o bairro de longe, sem repetir")
}

// Imóveis grava e lê finalidade e tipo em todos os caminhos e filtra por eles; o banco
// recusa imóvel sem os campos e os campos fora de Imóveis.
func TestListingRepo_PropertyFields(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	price, month := 800.0, domain.PeriodMonth
	sale, rent := domain.PurposeSale, domain.PurposeRent
	house, land := domain.PropertyHouse, domain.PropertyLand

	mk := func(title string, purpose domain.ListingPurpose, typ domain.PropertyType, period *domain.PricePeriod) domain.Listing {
		l := testutil.NewListing(owner, title)
		l.Category, l.Price, l.Purpose, l.PropertyType, l.Period = domain.CategoryProperty, &price, &purpose, &typ, period
		return l
	}
	houseSale := mk("Casa à venda", sale, house, nil)
	houseRent := mk("Casa para alugar", rent, house, &month)
	landSale := mk("Terreno", sale, land, nil)
	for _, l := range []domain.Listing{houseSale, houseRent, landSale} {
		require.NoError(t, repo.Create(ctx, l))
	}
	plain := testutil.NewListing(owner, "Geladeira")
	plain.Category, plain.Price = domain.CategorySale, &price
	require.NoError(t, repo.Create(ctx, plain))

	got, err := repo.GetByID(ctx, houseRent.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Purpose)
	require.NotNil(t, got.PropertyType)
	assert.Equal(t, domain.PurposeRent, *got.Purpose)
	assert.Equal(t, domain.PropertyHouse, *got.PropertyType)
	assert.Equal(t, domain.PeriodMonth, *got.Period)

	ids := func(f repository.ListingFilter) []uuid.UUID {
		f.UserID = &owner
		listed, err := repo.List(ctx, f)
		require.NoError(t, err)
		return listingIDs(listed)
	}
	assert.ElementsMatch(t, []uuid.UUID{houseSale.ID, houseRent.ID, landSale.ID}, ids(repository.ListingFilter{Category: domain.CategoryProperty}))
	assert.ElementsMatch(t, []uuid.UUID{houseRent.ID}, ids(repository.ListingFilter{Purpose: domain.PurposeRent}))
	assert.ElementsMatch(t, []uuid.UUID{houseSale.ID, houseRent.ID}, ids(repository.ListingFilter{PropertyType: domain.PropertyHouse}))
	assert.ElementsMatch(t, []uuid.UUID{houseSale.ID}, ids(repository.ListingFilter{Purpose: domain.PurposeSale, PropertyType: domain.PropertyHouse}))
	assert.Equal(t, []uuid.UUID{plain.ID}, ids(repository.ListingFilter{Category: domain.CategorySale}), "Venda não traz imóveis")

	apt := domain.PropertyApartment
	got.PropertyType = &apt
	require.NoError(t, repo.UpdateDetails(ctx, got))
	got, err = repo.GetByID(ctx, houseRent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.PropertyApartment, *got.PropertyType)
	got.PropertyType = &land
	require.NoError(t, repo.Update(ctx, got))
	got, err = repo.GetByID(ctx, houseRent.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.PropertyLand, *got.PropertyType)

	bad := mk("Sem tipo", sale, house, nil)
	bad.PropertyType = nil
	assert.Error(t, repo.Create(ctx, bad), "imóvel sem tipo")
	bad = mk("Aluguel sem período", rent, house, nil)
	assert.Error(t, repo.Create(ctx, bad), "imóvel para alugar sem período")
	stray := testutil.NewListing(owner, "Venda com tipo")
	stray.Category, stray.Price, stray.PropertyType = domain.CategorySale, &price, &house
	assert.Error(t, repo.Create(ctx, stray), "tipo fora de Imóveis")
}

func TestListingRepo_ReplacePhotoKeepsPosition(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "fotos")
	l.Photos = []string{"http://x/1.jpg", "http://x/2.jpg", "http://x/3.jpg"}
	require.NoError(t, repo.Create(ctx, l))

	changed, err := repo.ReplacePhoto(ctx, l.ID, "http://x/2.jpg", "http://x/novo.jpg")
	require.NoError(t, err)
	assert.True(t, changed)
	changed, err = repo.ReplacePhoto(ctx, l.ID, "http://x/2.jpg", "http://x/outro.jpg")
	require.NoError(t, err)
	assert.False(t, changed, "a foto antiga já saiu")
	changed, err = repo.ReplacePhoto(ctx, uuid.New(), "http://x/1.jpg", "http://x/outro.jpg")
	require.NoError(t, err)
	assert.False(t, changed, "anúncio que não existe")

	got, err := repo.GetByID(ctx, l.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"http://x/1.jpg", "http://x/novo.jpg", "http://x/3.jpg"}, got.Photos)
}

func TestListingRepo_SellerOf(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	_, err := pool.Exec(ctx, `UPDATE users SET name = '  Ana Paula Souza ', created_at = '2025-03-31 23:30:00+00' WHERE id = $1`, owner)
	require.NoError(t, err)
	var ids []uuid.UUID
	for _, st := range []domain.ListingStatus{domain.ListingActive, domain.ListingActive, domain.ListingPaused, domain.ListingSold, domain.ListingExpired} {
		l := testutil.NewListing(owner, "Item")
		l.Status = st
		require.NoError(t, repo.Create(ctx, l))
		ids = append(ids, l.ID)
	}
	require.NoError(t, repo.Create(ctx, testutil.NewListing(testutil.SeedUser(t, pool), "De outra pessoa")))

	got, err := repo.SellerOf(ctx, owner)

	require.NoError(t, err)
	assert.Equal(t, domain.ListingSeller{FirstName: "Ana", MemberSince: "2025-03", ActiveListings: 2}, got)

	_, err = repo.SellerOf(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}
