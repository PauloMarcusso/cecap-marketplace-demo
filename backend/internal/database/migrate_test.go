package database

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// freshDatabase cria um banco vazio só para o teste (migrations sobem e descem nele sem
// mexer no banco compartilhado dos outros testes) e devolve a URL dele.
func freshDatabase(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, base)
	require.NoError(t, err)
	t.Cleanup(admin.Close)

	name := "cecap_mig_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	u, err := url.Parse(base)
	require.NoError(t, err)
	u.Path = "/" + name
	return u.String()
}

func newMigrate(t *testing.T, dbURL string) *migrate.Migrate {
	t.Helper()
	src, err := iofs.New(migrationsFS, "migrations")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", src, dbURL)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = m.Close() })
	return m
}

func columnExists(t *testing.T, pool *pgxpool.Pool, table, column string) bool {
	t.Helper()
	var ok bool
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = $1 AND column_name = $2)`,
		table, column).Scan(&ok))
	return ok
}

func tableExists(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var ok bool
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT to_regclass($1) IS NOT NULL`, table).Scan(&ok))
	return ok
}

// A 000010 confirma quem já tinha conta e volta atrás sem deixar resto.
func TestMigration10_ConfirmsExistingAccountsAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(9))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	existing := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Antiga', $2, 'hash')`,
		existing, fmt.Sprintf("antiga_%s@test.com", existing))
	require.NoError(t, err)

	require.NoError(t, m.Migrate(10))
	var confirmed bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT email_confirmed_at IS NOT NULL FROM users WHERE id = $1`, existing).Scan(&confirmed))
	assert.True(t, confirmed, "conta que já existia fica confirmada")
	assert.True(t, tableExists(t, pool, "one_time_links"))

	fresh := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Nova', $2, 'hash')`,
		fresh, fmt.Sprintf("nova_%s@test.com", fresh))
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT email_confirmed_at IS NOT NULL FROM users WHERE id = $1`, fresh).Scan(&confirmed))
	assert.False(t, confirmed, "conta criada depois da migration começa sem confirmação")

	require.NoError(t, m.Migrate(9))
	assert.False(t, columnExists(t, pool, "users", "email_confirmed_at"))
	assert.False(t, tableExists(t, pool, "one_time_links"))

	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

// A 000011 dá bairro a todo usuário e anúncio antigo, tira a situação core/satellite e
// volta atrás para o esquema anterior.
func TestMigration11_GivesEveryUserAndListingANeighborhoodAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(10))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	insertUser := func(hood, city, state string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash, neighborhood, city, state)
            VALUES ($1, 'Antiga', $2, 'hash', $3, $4, $5)`, id, fmt.Sprintf("u_%s@test.com", id), hood, city, state)
		require.NoError(t, err)
		return id
	}
	insertListing := func(owner uuid.UUID) uuid.UUID {
		t.Helper()
		id := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, expires_at)
            VALUES ($1, $2, 'Sofá', 'sale', NOW() + INTERVAL '30 days')`, id, owner)
		require.NoError(t, err)
		return id
	}

	var cecapID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM neighborhoods WHERE name = 'Parque Cecap'`).Scan(&cecapID))
	cecap := insertUser("Parque Cecap", "Guarulhos", "SP")
	_, err = pool.Exec(ctx, `UPDATE users SET neighborhood_id = $1 WHERE id = $2`, cecapID, cecap)
	require.NoError(t, err)
	miriam1 := insertUser("Vila Miriam", "Guarulhos", "SP")
	miriam2 := insertUser(" vila MÍRIAM ", "guarulhos", "sp")
	cunha1 := insertUser("", "Cunha", "SP")
	cunha2 := insertUser("  ", "Cunha", "SP")
	// Texto que bate com um bairro que já existia: só pode ter vindo do navegador.
	typed := insertUser(" parque CECÁP ", "Guarulhos", "sp")
	cecapListing := insertListing(cecap)
	miriamListing := insertListing(miriam1)
	cunhaListing := insertListing(cunha1)
	typedListing := insertListing(typed)

	require.NoError(t, m.Migrate(11))
	assert.False(t, columnExists(t, pool, "neighborhoods", "tier"))
	assert.True(t, columnExists(t, pool, "neighborhoods", "kind"))

	type hood struct {
		id                      uuid.UUID
		name, city, state, kind string
	}
	hoodOf := func(table string, id uuid.UUID) hood {
		t.Helper()
		var h hood
		require.NoError(t, pool.QueryRow(ctx, `SELECT n.id, n.name, n.city, n.state, n.kind
            FROM `+table+` x JOIN neighborhoods n ON n.id = x.neighborhood_id WHERE x.id = $1`, id).
			Scan(&h.id, &h.name, &h.city, &h.state, &h.kind))
		return h
	}

	assert.Equal(t, cecapID, hoodOf("users", cecap).id, "quem já tinha bairro continua nele")
	miriam := hoodOf("users", miriam1)
	assert.Equal(t, hood{miriam.id, "Vila Miriam", "Guarulhos", "SP", "bairro"}, miriam, "bairro criado do que estava gravado")
	assert.Equal(t, miriam.id, hoodOf("users", miriam2).id, "grafia com outra caixa, acento e espaços cai no mesmo bairro")
	cunha := hoodOf("users", cunha1)
	assert.Equal(t, hood{cunha.id, "Cunha", "Cunha", "SP", "cidade"}, cunha, "sem bairro gravado: a cidade toda")
	assert.Equal(t, cunha.id, hoodOf("users", cunha2).id)
	guarulhos := hoodOf("users", typed)
	assert.Equal(t, hood{guarulhos.id, "Guarulhos", "Guarulhos", "SP", "cidade"}, guarulhos,
		"texto igual a bairro que já existia vai para a cidade toda, não para o Parque Cecap")
	assert.NotEqual(t, cecapID, guarulhos.id)

	var orphans int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE neighborhood_id IS NULL`).Scan(&orphans))
	assert.Zero(t, orphans, "todo usuário tem bairro")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE neighborhood_id IS NULL`).Scan(&orphans))
	assert.Zero(t, orphans, "todo anúncio tem bairro")
	assert.Equal(t, cecapID, hoodOf("listings", cecapListing).id)
	assert.Equal(t, miriam.id, hoodOf("listings", miriamListing).id, "anúncio sem bairro recebe o do dono")
	assert.Equal(t, cunha.id, hoodOf("listings", cunhaListing).id)
	assert.Equal(t, guarulhos.id, hoodOf("listings", typedListing).id)

	_, err = pool.Exec(ctx, `INSERT INTO neighborhoods (name, city, state) VALUES ('VILA MIRIAM ', 'Guarulhos', 'SP')`)
	assert.Error(t, err, "a unicidade ignora caixa, acentos e espaços")

	require.NoError(t, m.Migrate(10))
	assert.True(t, columnExists(t, pool, "neighborhoods", "tier"))
	assert.False(t, columnExists(t, pool, "neighborhoods", "kind"))
	var tiers []string
	rows, err := pool.Query(ctx, `SELECT name || ':' || tier FROM neighborhoods ORDER BY name`)
	require.NoError(t, err)
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		tiers = append(tiers, s)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"Parque Cecap:core", "Vila Barros:satellite", "Vila Fátima:satellite"}, tiers)
	var cecapHood, miriamHood *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT neighborhood_id FROM users WHERE id = $1`, cecap).Scan(&cecapHood))
	assert.Equal(t, &cecapID, cecapHood)
	require.NoError(t, pool.QueryRow(ctx, `SELECT neighborhood_id FROM users WHERE id = $1`, miriam1).Scan(&miriamHood))
	assert.Nil(t, miriamHood, "bairro criado pela abertura some na volta e o usuário volta a ser other")

	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

// A 000012 troca o tipo da visibilidade do contato: cecap_only vira neighborhood_only,
// registered_only e public viram registered. Na volta, neighborhood_only vira cecap_only
// e registered vira registered_only (public não volta: não há como saber quem era).
func TestMigration12_ConvertsContactVisibilityAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(11))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	owner := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Dono', $2, 'hash')`,
		owner, fmt.Sprintf("dono_%s@test.com", owner))
	require.NoError(t, err)
	insertListing := func(visibility string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, expires_at, contact_visibility)
            VALUES ($1, $2, 'Sofá', 'sale', NOW() + INTERVAL '30 days', $3)`, id, owner, visibility)
		require.NoError(t, err)
		return id
	}
	visibilityOf := func(id uuid.UUID) string {
		t.Helper()
		var v string
		require.NoError(t, pool.QueryRow(ctx, `SELECT contact_visibility::text FROM listings WHERE id = $1`, id).Scan(&v))
		return v
	}
	cecapOnly := insertListing("cecap_only")
	registeredOnly := insertListing("registered_only")
	public := insertListing("public")

	require.NoError(t, m.Migrate(12))
	assert.Equal(t, "neighborhood_only", visibilityOf(cecapOnly))
	assert.Equal(t, "registered", visibilityOf(registeredOnly))
	assert.Equal(t, "registered", visibilityOf(public))

	var labels []string
	rows, err := pool.Query(ctx, `SELECT unnest(enum_range(NULL::contact_visibility))::text`)
	require.NoError(t, err)
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		labels = append(labels, s)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"neighborhood_only", "registered"}, labels, "os valores antigos saem do tipo")

	_, err = pool.Exec(ctx, `INSERT INTO listings (user_id, title, category, expires_at, contact_visibility)
        VALUES ($1, 'Mesa', 'sale', NOW(), 'cecap_only')`, owner)
	assert.Error(t, err, "valor antigo é recusado")
	fresh := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, expires_at)
        VALUES ($1, $2, 'Mesa', 'sale', NOW())`, fresh, owner)
	require.NoError(t, err)
	assert.Equal(t, "neighborhood_only", visibilityOf(fresh), "o padrão é só do meu bairro")

	require.NoError(t, m.Migrate(11))
	assert.Equal(t, "cecap_only", visibilityOf(cecapOnly))
	assert.Equal(t, "registered_only", visibilityOf(registeredOnly))
	assert.Equal(t, "registered_only", visibilityOf(public))
	assert.Equal(t, "cecap_only", visibilityOf(fresh))

	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

func TestMigration13_DropsCondominiumsAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(12))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	user := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash, condominium_id, block, apartment)
        VALUES ($1, 'Ana', $2, 'hash', (SELECT id FROM condominiums LIMIT 1), 'B', '12')`,
		user, fmt.Sprintf("ana_%s@test.com", user))
	require.NoError(t, err)

	require.NoError(t, m.Migrate(13))
	assert.False(t, tableExists(t, pool, "condominiums"))
	for _, c := range []string{"condominium_id", "block", "apartment"} {
		assert.False(t, columnExists(t, pool, "users", c), c)
	}
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1`, user).Scan(&n))
	assert.Equal(t, 1, n, "o usuário continua existindo")

	require.NoError(t, m.Migrate(12))
	assert.True(t, tableExists(t, pool, "condominiums"))
	for _, c := range []string{"condominium_id", "block", "apartment"} {
		assert.True(t, columnExists(t, pool, "users", c), c)
	}
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM condominiums`).Scan(&n))
	assert.Equal(t, 10, n)

	require.NoError(t, m.Migrate(13))
	assert.False(t, tableExists(t, pool, "condominiums"))
}

// A 000014 cria as fronteiras conhecidas (cada par uma vez) e volta atrás sem resto. Os
// bairros continuam como estavam.
func TestMigration14_CreatesKnownBordersAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(13))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	var hoods int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM neighborhoods`).Scan(&hoods))

	require.NoError(t, m.Migrate(14))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `
        SELECT count(*) FROM neighborhood_borders nb
          JOIN neighborhoods c ON c.id IN (nb.a_id, nb.b_id) AND c.name = 'Parque Cecap'
          JOIN neighborhoods o ON o.id IN (nb.a_id, nb.b_id) AND o.id <> c.id
         WHERE o.name IN ('Vila Barros', 'Vila Fátima')`).Scan(&n))
	assert.Equal(t, 2, n, "Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima, uma vez cada")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM neighborhood_borders`).Scan(&n))
	assert.Equal(t, 2, n, "só esses dois pares")
	var after int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM neighborhoods`).Scan(&after))
	assert.Equal(t, hoods, after, "a migration não cria nem apaga bairros")

	require.NoError(t, m.Migrate(13))
	assert.False(t, tableExists(t, pool, "neighborhood_borders"))
	require.NoError(t, m.Migrate(14))
	assert.True(t, tableExists(t, pool, "neighborhood_borders"))
}

// A 000015 cria a data da troca de senha e aceita links de redefinição; ao descer, os
// links de redefinição saem e os de confirmação ficam.
func TestMigration15_PasswordResetIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(14))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	user := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Antiga', $2, 'hash')`,
		user, fmt.Sprintf("antiga_%s@test.com", user))
	require.NoError(t, err)
	insertLink := func(kind string) error {
		_, err := pool.Exec(ctx, `INSERT INTO one_time_links (user_id, kind, token_hash, expires_at)
            VALUES ($1, $2, $3, NOW() + interval '1 hour')`, user, kind, uuid.NewString())
		return err
	}
	require.Error(t, insertLink("password_reset"), "antes da 000015 o tipo não existe")
	require.NoError(t, insertLink("email_confirmation"))

	require.NoError(t, m.Migrate(15))
	assert.True(t, columnExists(t, pool, "users", "password_changed_at"))
	var changed bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT password_changed_at IS NOT NULL FROM users WHERE id = $1`, user).Scan(&changed))
	assert.False(t, changed, "conta que nunca trocou a senha fica sem data")
	require.NoError(t, insertLink("password_reset"))
	require.Error(t, insertLink("outro"), "o CHECK continua fechado")

	require.NoError(t, m.Migrate(14))
	assert.False(t, columnExists(t, pool, "users", "password_changed_at"))
	var kinds []string
	rows, err := pool.Query(ctx, `SELECT kind FROM one_time_links WHERE user_id = $1`, user)
	require.NoError(t, err)
	for rows.Next() {
		var k string
		require.NoError(t, rows.Scan(&k))
		kinds = append(kinds, k)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"email_confirmation"}, kinds)

	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

func enumLabels(t *testing.T, pool *pgxpool.Pool, typ string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT unnest(enum_range(NULL::`+typ+`))::text`)
	require.NoError(t, err)
	var labels []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		labels = append(labels, s)
	}
	require.NoError(t, rows.Err())
	return labels
}

// A 000017 acrescenta o aluguel às categorias e a 000018 cria o período do preço, nulo
// nos outros tipos e obrigatório no aluguel. Anúncios antigos continuam como estavam, e
// as duas voltam atrás sem mexer neles.
func TestMigrations17And18_RentWithPricePeriodAndAreReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(16))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	owner := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Dono', $2, 'hash')`,
		owner, fmt.Sprintf("dono_%s@test.com", owner))
	require.NoError(t, err)
	old := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, price, expires_at)
        VALUES ($1, $2, 'Sofá', 'sale', 350, NOW() + INTERVAL '30 days')`, old, owner)
	require.NoError(t, err)

	require.NoError(t, m.Migrate(17))
	assert.Contains(t, enumLabels(t, pool, "listing_category"), "rent")
	require.NoError(t, m.Migrate(18))
	assert.True(t, columnExists(t, pool, "listings", "price_period"))
	assert.Equal(t, []string{"day", "week", "month"}, enumLabels(t, pool, "price_period"))

	var title, category string
	var period *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT title, category::text, price_period::text FROM listings WHERE id = $1`, old).
		Scan(&title, &category, &period))
	assert.Equal(t, "Sofá", title)
	assert.Equal(t, "sale", category)
	assert.Nil(t, period, "anúncio antigo fica sem período")

	insert := func(category string, period any) error {
		_, err := pool.Exec(ctx, `INSERT INTO listings (user_id, title, category, price, price_period, expires_at)
            VALUES ($1, 'Casa', $2, 800, $3, NOW() + INTERVAL '30 days')`, owner, category, period)
		return err
	}
	assert.NoError(t, insert("rent", "month"))
	assert.Error(t, insert("rent", nil), "aluguel sem período")
	assert.Error(t, insert("sale", "month"), "venda com período")
	assert.Error(t, insert("rent", "year"), "período fora da lista")

	// Com aluguel gravado, a volta é recusada e nada muda: a coluna e o período ficam.
	require.Error(t, m.Migrate(17), "não desce com aluguéis")
	assert.True(t, columnExists(t, pool, "listings", "price_period"))
	var rentPeriods int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT count(*) FROM listings WHERE category = 'rent' AND price_period = 'month'`).Scan(&rentPeriods))
	assert.Equal(t, 1, rentPeriods, "o aluguel continua com o período")
	require.NoError(t, m.Force(18), "a recusa deixa a versão suja; volta para a 18")

	_, err = pool.Exec(ctx, `DELETE FROM listings WHERE category = 'rent'`)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(17))
	assert.False(t, columnExists(t, pool, "listings", "price_period"))
	var typeExists bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_regtype('price_period') IS NOT NULL`).Scan(&typeExists))
	assert.False(t, typeExists, "o tipo do período sai na volta")
	require.NoError(t, m.Migrate(16))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE id = $1`, old).Scan(&n))
	assert.Equal(t, 1, n, "o anúncio antigo continua")

	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

// A 000026 acrescenta Imóveis às categorias e a 000027 cria finalidade e tipo, exigidos em
// Imóveis e nulos nas outras categorias, e estende o período ao imóvel para alugar. Anúncios
// antigos ficam como estavam, e a volta é recusada com imóveis gravados.
func TestMigrations26And27_PropertyFieldsAndAreReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(25))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	owner := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Dono', $2, 'hash')`,
		owner, fmt.Sprintf("dono_%s@test.com", owner))
	require.NoError(t, err)
	old := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, price, expires_at)
        VALUES ($1, $2, 'Casa antiga', 'rent', 0, NOW() + INTERVAL '30 days')`, old, owner)
	require.Error(t, err, "aluguel sem período já era recusado") // 000018
	_, err = pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, price, price_period, expires_at)
        VALUES ($1, $2, 'Casa antiga', 'rent', 800, 'month', NOW() + INTERVAL '30 days')`, old, owner)
	require.NoError(t, err)

	require.NoError(t, m.Migrate(26))
	assert.Contains(t, enumLabels(t, pool, "listing_category"), "property")
	require.NoError(t, m.Migrate(27))
	assert.Equal(t, []string{"sale", "rent"}, enumLabels(t, pool, "listing_purpose"))
	assert.Equal(t, []string{"house", "apartment", "room", "land", "commercial"}, enumLabels(t, pool, "property_type"))

	var category string
	var purpose, ptype *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT category::text, purpose::text, property_type::text FROM listings WHERE id = $1`, old).
		Scan(&category, &purpose, &ptype))
	assert.Equal(t, "rent", category, "a migration não reclassifica nenhum anúncio")
	assert.Nil(t, purpose)
	assert.Nil(t, ptype)

	insert := func(category string, purpose, ptype, period any) error {
		_, err := pool.Exec(ctx, `INSERT INTO listings (user_id, title, category, price, purpose, property_type, price_period, expires_at)
            VALUES ($1, 'Imóvel', $2, 800, $3, $4, $5, NOW() + INTERVAL '30 days')`, owner, category, purpose, ptype, period)
		return err
	}
	assert.NoError(t, insert("property", "sale", "house", nil))
	assert.NoError(t, insert("property", "rent", "room", "month"))
	assert.Error(t, insert("property", nil, "house", nil), "imóvel sem finalidade")
	assert.Error(t, insert("property", "sale", nil, nil), "imóvel sem tipo")
	assert.Error(t, insert("property", "rent", "house", nil), "aluguel de imóvel sem período")
	assert.Error(t, insert("property", "sale", "house", "month"), "venda de imóvel com período")
	assert.Error(t, insert("property", "sale", "castelo", nil), "tipo fora da lista")
	assert.Error(t, insert("sale", "sale", "house", nil), "finalidade fora de Imóveis")
	assert.Error(t, insert("sale", nil, "house", nil), "tipo fora de Imóveis")
	assert.NoError(t, insert("rent", nil, nil, "week"), "o aluguel comum continua valendo")

	require.Error(t, m.Migrate(26), "não desce com imóveis")
	assert.True(t, columnExists(t, pool, "listings", "purpose"))
	require.NoError(t, m.Force(27))

	_, err = pool.Exec(ctx, `DELETE FROM listings WHERE category = 'property'`)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(26))
	assert.False(t, columnExists(t, pool, "listings", "purpose"))
	assert.False(t, columnExists(t, pool, "listings", "property_type"))
	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

// A 000028 só troca o DEFAULT da visibilidade do contato para registered ("Todos"):
// anúncio que já existe mantém a visibilidade que tinha (sem UPDATE), e a volta
// restaura o padrão antigo.
func TestMigration28_ContactDefaultRegisteredAndIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(27))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	owner := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Dono', $2, 'hash')`,
		owner, fmt.Sprintf("dono_%s@test.com", owner))
	require.NoError(t, err)
	insertDefault := func() uuid.UUID {
		t.Helper()
		id := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO listings (id, user_id, title, category, expires_at)
            VALUES ($1, $2, 'Mesa', 'giveaway', NOW() + INTERVAL '30 days')`, id, owner)
		require.NoError(t, err)
		return id
	}
	visibilityOf := func(id uuid.UUID) string {
		t.Helper()
		var v string
		require.NoError(t, pool.QueryRow(ctx, `SELECT contact_visibility::text FROM listings WHERE id = $1`, id).Scan(&v))
		return v
	}
	old := insertDefault()
	require.Equal(t, "neighborhood_only", visibilityOf(old))

	require.NoError(t, m.Migrate(28))
	assert.Equal(t, "neighborhood_only", visibilityOf(old), "anúncio existente não muda")
	fresh := insertDefault()
	assert.Equal(t, "registered", visibilityOf(fresh), "o padrão passa a ser Todos")

	require.NoError(t, m.Migrate(27))
	assert.Equal(t, "registered", visibilityOf(fresh), "a volta também não reescreve dados")
	assert.Equal(t, "neighborhood_only", visibilityOf(insertDefault()), "a volta restaura o padrão antigo")
	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}

// A 000029 cria a tabela de destaques e a volta a apaga; subir de novo funciona.
func TestMigration29_HighlightsIsReversible(t *testing.T) {
	dbURL := freshDatabase(t)
	m := newMigrate(t, dbURL)
	require.NoError(t, m.Migrate(28))

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	assert.False(t, columnExists(t, pool, "highlights", "kind"))
	require.NoError(t, m.Migrate(29))
	assert.True(t, columnExists(t, pool, "highlights", "kind"))
	assert.True(t, columnExists(t, pool, "highlights", "revision_of"))
	assert.True(t, columnExists(t, pool, "highlights", "rules_version"))
	require.NoError(t, m.Migrate(28))
	assert.False(t, columnExists(t, pool, "highlights", "kind"))
	require.NoError(t, m.Up(), "sobe de novo depois de descer")
}
