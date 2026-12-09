// Package seed popula o ambiente local com contas e anúncios de exemplo.
//
// Tudo passa pelos services da aplicação (mesmas validações, mesmo bcrypt, mesma
// expiração de 30 dias) e é idempotente: usuários são identificados pelo e-mail e
// anúncios pelo título dentro do dono, então rodar de novo não duplica nada.
package seed

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
)

// fotosFS guarda as fotos de exemplo (banco livre; fonte e licença em fotos/LICENCAS.md).
// Servem só ao ambiente local: o seed não roda em produção.
//
//go:embed fotos/*.jpg
var fotosFS embed.FS

// Password é a senha de todas as contas de exemplo.
const Password = "senha12345"

type Deps struct {
	Auth         *service.AuthService
	Users        service.UserStore
	Listings     *service.ListingService
	ListingStore service.ListingStore // para levar um anúncio ao estado "expirado"
	// Reports grava as denúncias de exemplo. Se for nil, o seed não cria denúncias.
	Reports *service.ReportService
	// Highlights cria os destaques de exemplo pelo caminho real (pedido, envio e aprovação
	// em nome do primeiro admin). Se for nil, o seed não cria destaques; sem armazenamento
	// também não, porque o banner exige a foto de fundo.
	Highlights *service.HighlightService
	// Admin suspende a conta de exemplo pelo caminho real (histórico do admin incluso). Se
	// for nil, o seed não suspende ninguém. A suspensão é feita em nome do primeiro admin.
	Admin *service.AdminService
	// Lookup é opcional. Se vier, consulta o CEP no cadastro; sem ele o seed funciona
	// offline, pois cada conta já leva bairro, cidade e UF corretos no formulário.
	Lookup service.AddressLookup
	// StorageEnabled indica S3/MinIO configurado. Sem ele, não há fotos e o Report traz um aviso.
	StorageEnabled bool
	MakeAdmin      func(ctx context.Context, userID uuid.UUID) error
	Now            func() time.Time
}

// Report conta só o que esta execução criou; numa base já populada ele vem zerado
// (exceto Warnings, que dependem da configuração).
type Report struct {
	UsersCreated    int
	ListingsCreated int
	PhotosAdded     int
	ReportsCreated  int
	// HighlightsCreated conta os destaques que o seed criou nesta execução.
	HighlightsCreated int
	// SuspensionsCreated conta as contas que o seed suspendeu nesta execução.
	SuspensionsCreated int
	Warnings           []string
}

// Role descreve a conta; só aparece no resumo impresso. Qualquer bairro publica e vê
// contato do mesmo jeito: o bairro só decide quem vê o contato "Só do meu bairro".
type Role string

const (
	RoleAdmin     Role = "admin, morador de Parque Cecap"
	RoleAdmin2    Role = "segundo admin, morador de Vila Barros"
	RoleMorador   Role = "morador de Parque Cecap"
	RoleSuspenso  Role = "morador de Parque Cecap, conta suspensa (com anúncio oculto)"
	RoleVizinho   Role = "morador de Vila Barros"
	RoleMiriam    Role = "moradora de Vila Miriam"
	RoleCidade    Role = "moradora de Cunha (cidade toda: CEP sem bairro)"
	RoleCentro    Role = "moradora de Centro (Guarulhos), com os anúncios de demonstração"
	RoleGopouva   Role = "morador de Gopoúva (Guarulhos), com os anúncios de demonstração"
	RoleDuplicado Role = "moradora de \"Jd. Cecap\", grafia duplicada de Parque Cecap (para testar a junção de bairros)"
)

type Account struct {
	Email string
	Name  string
	Role  Role

	// Endereço do cadastro. Sem consulta de CEP, o bairro do formulário liga (ou cria) o
	// bairro do morador; bairro vazio liga à cidade toda, como um CEP sem bairro no ViaCEP.
	CEP, Street, Neighborhood, City, State string
}

// Accounts são as contas criadas pelo seed, todas com a senha Password: bairros de
// Guarulhos e uma cidade com CEP único.
var Accounts = []Account{
	{Email: "admin@cecap.dev", Name: "Admin Cecap", Role: RoleAdmin,
		CEP: "07190050", Street: "Avenida Odair Santanelli", Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"},
	{Email: "morador@cecap.dev", Name: "Ana Moradora", Role: RoleMorador,
		CEP: "07190050", Street: "Avenida Odair Santanelli", Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"},
	{Email: "vizinho@cecap.dev", Name: "Bruno Vizinho", Role: RoleVizinho,
		CEP: "07192000", Street: "Rua José Gomes Otero", Neighborhood: "Vila Barros", City: "Guarulhos", State: "SP"},
	{Email: "miriam@cecap.dev", Name: "Carla Miriam", Role: RoleMiriam,
		CEP: "07190000", Street: "Avenida Monteiro Lobato", Neighborhood: "Vila Miriam", City: "Guarulhos", State: "SP"},
	{Email: "cunha@cecap.dev", Name: "Dora Cunha", Role: RoleCidade,
		CEP: "12530000", Street: "Rua Dr. Paulo Virgínio", City: "Cunha", State: "SP"},
	{Email: "admin2@cecap.dev", Name: "Edu Admin", Role: RoleAdmin2,
		CEP: "07192000", Street: "Rua José Gomes Otero", Neighborhood: "Vila Barros", City: "Guarulhos", State: "SP"},
	{Email: "suspenso@cecap.dev", Name: "Fábio Suspenso", Role: RoleSuspenso,
		CEP: "07190050", Street: "Avenida Odair Santanelli", Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"},
	// Contas da vitrine de demonstração: bairros sem fronteira com os outros, para os anúncios novos
	// (fotos e casos difíceis de layout) não mexerem nas contagens dos cenários de alcance do guia.
	{Email: "helena@cecap.dev", Name: "Helena Centro", Role: RoleCentro,
		CEP: "07010000", Street: "Praça Getúlio Vargas", Neighborhood: "Centro", City: "Guarulhos", State: "SP"},
	{Email: "gustavo@cecap.dev", Name: "Gustavo Gopoúva", Role: RoleGopouva,
		CEP: "07115000", Street: "Avenida Tiradentes", Neighborhood: "Gopoúva", City: "Guarulhos", State: "SP"},
	// Bairro de grafia duplicada: o ViaCEP às vezes devolve "Jd. Cecap" para o mesmo lugar. Existe só
	// para a junção de bairros do admin (guia e Postman); nada mais usa essa conta nem esse bairro.
	{Email: "jdcecap@cecap.dev", Name: "Gabi Duplicada", Role: RoleDuplicado,
		CEP: "07190050", Street: "Avenida Odair Santanelli", Neighborhood: "Jd. Cecap", City: "Guarulhos", State: "SP"},
}

// Primeiro admin do seed: quem assina a suspensão de exemplo no histórico.
const firstAdminEmail = "admin@cecap.dev"

// suspendedEmail é a conta que o seed deixa suspensa, com uma suspensão anterior já
// encerrada (aparece em "suspensões anteriores" no detalhe).
const suspendedEmail = "suspenso@cecap.dev"

const (
	firstSuspensionReason = "Anúncio repetido em vários bairros."
	lastSuspensionReason  = "Contato suspeito em anúncio, após aviso anterior."
)

type listingSeed struct {
	owner  string
	input  service.ListingInput
	status domain.ListingStatus // estado final desejado
	photos []string             // arquivos de fotos/, na ordem; vazio = sem foto
}

func ptr[T any](v T) *T { return &v }

var listings = []listingSeed{
	{owner: "morador@cecap.dev", status: domain.ListingActive, photos: []string{"bicicleta.jpg"},
		input: service.ListingInput{Title: "Bicicleta aro 29", Description: "Pouco uso, revisada em setembro.",
			Category: domain.CategorySale, Price: ptr(450.0), ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "morador@cecap.dev", status: domain.ListingActive, photos: []string{"sofa.jpg"},
		input: service.ListingInput{Title: "Sofá 3 lugares", Description: "Tecido suede, retiro no bloco B.",
			Category: domain.CategorySale, Price: ptr(350.0), ContactPhone: ptr("11999990000"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "morador@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Aulas de violão", Description: "Iniciantes e intermediários, aos sábados.",
			Category: domain.CategoryService, Price: ptr(60.0), ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "morador@cecap.dev", status: domain.ListingPaused,
		input: service.ListingInput{Title: "Geladeira Brastemp 400 L", Description: "Frost free, funcionando.",
			Category: domain.CategorySale, Price: ptr(900.0), ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "morador@cecap.dev", status: domain.ListingExpired,
		input: service.ListingInput{Title: "Mesa de jantar 6 lugares", Description: "Madeira maciça.",
			Category: domain.CategorySale, Price: ptr(300.0), ContactPhone: ptr("11999990000"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "vizinho@cecap.dev", status: domain.ListingActive, photos: []string{"roupas-de-bebe.jpg"},
		input: service.ListingInput{Title: "Roupas de bebê", Description: "Tamanhos RN a 6 meses.",
			Category: domain.CategoryGiveaway, ContactPhone: ptr("11977776666"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "vizinho@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Procuro bicicleta infantil", Description: "Aro 16, para criança de 5 anos.",
			Category: domain.CategoryWanted, ContactWhatsApp: ptr("11977776666"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "vizinho@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Conserto de celulares", Description: "Troca de tela e bateria.",
			Category: domain.CategoryService, Price: ptr(80.0), ContactWhatsApp: ptr("11966665555"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	// Do dono suspenso: o anúncio continua ativo, mas fica fora do feed e do detalhe público.
	{owner: "suspenso@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Violão de nylon", Description: "Pouco usado, com capa.",
			Category: domain.CategorySale, Price: ptr(200.0), ContactWhatsApp: ptr("11944442222"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "miriam@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Cadeira de escritório", Description: "Giratória, com regulagem de altura.",
			Category: domain.CategorySale, Price: ptr(120.0), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	// Pausado de propósito: não entra no feed, então as contagens dos outros bairros não mudam.
	{owner: "jdcecap@cecap.dev", status: domain.ListingPaused,
		input: service.ListingInput{Title: "Ventilador de mesa", Description: "Funcionando, duas velocidades.",
			Category: domain.CategorySale, Price: ptr(40.0), ContactWhatsApp: ptr("11933331111"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "cunha@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Queijo artesanal", Description: "Feito na roça, peça de 1 kg.",
			Category: domain.CategorySale, Price: ptr(45.0), ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactRegistered}},

	// Anúncios de demonstração (dos moradores de Centro e Gopoúva): dão à vitrine conteúdo de verdade (fotos,
	// as 5 categorias) e os casos difíceis de layout: título longo, sem foto, várias fotos, foto em retrato,
	// preço longo e aluguel com período. Ficam em bairros próprios, sem fronteira, para não mexer nas
	// contagens do "Meu bairro" dos outros; e não repetem as palavras que a busca do guia usa
	// ("bicicleta", "sofá", "violão", "cadeira").
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"ferramentas-1.jpg", "ferramentas-2.jpg"},
		input: service.ListingInput{Title: "Kit de ferramentas completo com maleta, chaves, alicates, martelo, trena e brocas, usado só em casa", Description: "Tudo em ótimo estado, sem uso de obra. Dá para ver e testar antes de levar.",
			Category: domain.CategorySale, Price: ptr(280.0), ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"tomate-retrato.jpg"},
		input: service.ListingInput{Title: "Pé de tomate-cereja em vaso", Description: "Já com frutos. Retirar no bloco B, aproveite a colheita.",
			Category: domain.CategoryGiveaway, ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"quarto-1.jpg", "quarto-2.jpg"},
		input: service.ListingInput{Title: "Quarto mobiliado para alugar", Description: "Cama de casal, armário e janela para a rua. Contas de água e luz incluídas.",
			Category: domain.CategoryProperty, Purpose: ptr(domain.PurposeRent), PropertyType: ptr(domain.PropertyRoom),
			Price: ptr(1100.0), Period: ptr(domain.PeriodMonth), ContactWhatsApp: ptr("11988887777"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"livros.jpg"},
		input: service.ListingInput{Title: "Livros de histórias infantis, 12 volumes", Description: "Coleção completa, algumas com marcas de uso. Levo até um ponto combinado.",
			Category: domain.CategoryGiveaway, ContactWhatsApp: ptr("11977776666"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"panela.jpg"},
		input: service.ListingInput{Title: "Panela de pressão 4,5 litros", Description: "Válvula nova, funcionando perfeitamente.",
			Category: domain.CategorySale, Price: ptr(60.0), ContactWhatsApp: ptr("11977776666"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Aluguel de mesas e tendas para festas", Description: "Entrego e busco no bairro. Preço por dia de uso.",
			Category: domain.CategoryRent, Price: ptr(80.0), Period: ptr(domain.PeriodDay), ContactWhatsApp: ptr("11977776666"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"apartamento-retrato.jpg", "apartamento-2.jpg"},
		input: service.ListingInput{Title: "Apartamento de 2 quartos para alugar, perto do comércio e do ponto de ônibus", Description: "Sacada, vaga de garagem coberta e portaria. Condomínio não incluso.",
			Category: domain.CategoryProperty, Purpose: ptr(domain.PurposeRent), PropertyType: ptr(domain.PropertyApartment),
			Price: ptr(2350.0), Period: ptr(domain.PeriodMonth), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"casa-1.jpg", "casa-2.jpg"},
		input: service.ListingInput{Title: "Casa com quintal e 3 quartos à venda", Description: "Escritura em dia, aceita financiamento. Visitas aos sábados.",
			Category: domain.CategoryProperty, Purpose: ptr(domain.PurposeSale), PropertyType: ptr(domain.PropertyHouse),
			Price: ptr(489900.5), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"mesa.jpg"},
		input: service.ListingInput{Title: "Mesa antiga de abas rebatíveis", Description: "Madeira escura, recém-envernizada. Vira mesa redonda ou encostada na parede.",
			Category: domain.CategorySale, Price: ptr(600.0), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"jade.jpg"},
		input: service.ListingInput{Title: "Planta jade em vaso verde", Description: "Cresceu bem, já com vários galhos. Vaso de cerâmica incluso.",
			Category: domain.CategorySale, Price: ptr(35.0), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"bolo.jpg"},
		input: service.ListingInput{Title: "Bolo caseiro por encomenda", Description: "Chocolate, cenoura e fubá. Encomendas com dois dias de antecedência.",
			Category: domain.CategoryService, Price: ptr(70.0), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "helena@cecap.dev", status: domain.ListingActive, photos: []string{"cao.jpg"},
		input: service.ListingInput{Title: "Passeio com cães no fim da tarde", Description: "Caminhadas de 40 minutos, com água e cuidado. Preço por passeio.",
			Category: domain.CategoryService, Price: ptr(25.0), ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "helena@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Procuro diarista duas vezes por semana", Description: "Casa de 2 quartos, terças e sextas. Combino o valor na conversa.",
			Category: domain.CategoryWanted, ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "helena@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Procuro estante para livros", Description: "Madeira ou metal, de uns 1,80 m. Pego eu mesma, se for no bairro.",
			Category: domain.CategoryWanted, ContactWhatsApp: ptr("11955554444"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"ovos.jpg"},
		input: service.ListingInput{Title: "Ovos caipiras, dúzia", Description: "De galinhas criadas soltas, colhidos no dia. Entrego na praça aos sábados.",
			Category: domain.CategorySale, Price: ptr(14.0), ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Terreno de 250 m² plano, murado, para construir", Description: "Documentação em ordem, água e luz na rua. Aceita proposta à vista.",
			Category: domain.CategoryProperty, Purpose: ptr(domain.PurposeSale), PropertyType: ptr(domain.PropertyLand),
			Price: ptr(185000.0), ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Sala comercial térrea na avenida para alugar", Description: "Banheiro, vitrine ampla e ponto para ar-condicionado. Boa para comércio ou consultório.",
			Category: domain.CategoryProperty, Purpose: ptr(domain.PurposeRent), PropertyType: ptr(domain.PropertyCommercial),
			Price: ptr(1800.0), Period: ptr(domain.PeriodMonth), ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"sitio.jpg"},
		input: service.ListingInput{Title: "Sítio para alugar no fim de semana, com churrasqueira e pomar", Description: "Casa grande, cozinha completa e muito verde. Aceita até 12 pessoas.",
			Category: domain.CategoryRent, Price: ptr(650.0), Period: ptr(domain.PeriodDay), ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactRegistered}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive, photos: []string{"manjericao-retrato.jpg"},
		input: service.ListingInput{Title: "Mudas de manjericão e hortelã", Description: "Em vasos pequenos, prontas para levar. Pego no portão.",
			Category: domain.CategoryGiveaway, ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Conserto de cercas e portões", Description: "Faço o serviço no sítio ou na cidade. Orçamento sem compromisso.",
			Category: domain.CategoryService, ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
	{owner: "gustavo@cecap.dev", status: domain.ListingActive,
		input: service.ListingInput{Title: "Procuro pedreiro para reforma de telhado", Description: "Casa pequena, telhado de telha colonial. Material por minha conta.",
			Category: domain.CategoryWanted, ContactWhatsApp: ptr("12944443333"),
			ContactVisibility: domain.ContactNeighborhoodOnly}},
}

// reportSeed é uma denúncia aberta de exemplo: quem denuncia (sempre uma conta do seed, com
// e-mail confirmado) e o anúncio de outra conta, achado pelo dono e pelo título.
type reportSeed struct {
	reporter string
	owner    string
	title    string
	reason   domain.ReportReason
	details  string
}

// reports deixa a fila do admin com casos: "Bicicleta aro 29" com três denúncias de pessoas
// e motivos diferentes (a primeira da fila) e "Conserto de celulares" com uma.
var reports = []reportSeed{
	{reporter: "vizinho@cecap.dev", owner: "morador@cecap.dev", title: "Bicicleta aro 29",
		reason: domain.ReasonScam, details: "Pediu o pagamento antes de mostrar a bicicleta."},
	{reporter: "miriam@cecap.dev", owner: "morador@cecap.dev", title: "Bicicleta aro 29",
		reason: domain.ReasonSpam, details: "O mesmo anúncio aparece repetido várias vezes."},
	{reporter: "cunha@cecap.dev", owner: "morador@cecap.dev", title: "Bicicleta aro 29",
		reason: domain.ReasonOther, details: "A foto parece de outro anúncio."},
	{reporter: "morador@cecap.dev", owner: "vizinho@cecap.dev", title: "Conserto de celulares",
		reason: domain.ReasonProhibited, details: "Diz vender peças de procedência duvidosa."},
}

func Run(ctx context.Context, d Deps) (Report, error) {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Lookup != nil {
		d.Auth.Lookup = d.Lookup
	}
	var rep Report
	if !d.StorageEnabled {
		rep.Warnings = append(rep.Warnings,
			"S3/MinIO não configurado: anúncios sem fotos")
	}

	ids := map[string]uuid.UUID{}
	for _, acc := range Accounts {
		id, created, err := ensureUser(ctx, d, acc)
		if err != nil {
			return rep, fmt.Errorf("usuário %s: %w", acc.Email, err)
		}
		if created {
			rep.UsersCreated++
		}
		ids[acc.Email] = id
		if acc.Role == RoleAdmin || acc.Role == RoleAdmin2 {
			if err := d.MakeAdmin(ctx, id); err != nil {
				return rep, fmt.Errorf("admin %s: %w", acc.Email, err)
			}
		}
	}

	for _, ls := range listings {
		created, photos, err := ensureListing(ctx, d, ids[ls.owner], ls)
		if err != nil {
			return rep, fmt.Errorf("anúncio %q: %w", ls.input.Title, err)
		}
		if created {
			rep.ListingsCreated++
		}
		rep.PhotosAdded += photos
	}

	if d.Reports != nil {
		for _, rs := range reports {
			created, err := ensureReport(ctx, d, ids, rs)
			if err != nil {
				return rep, fmt.Errorf("denúncia de %s a %q: %w", rs.reporter, rs.title, err)
			}
			if created {
				rep.ReportsCreated++
			}
		}
	}

	if d.Highlights != nil {
		if !d.StorageEnabled {
			rep.Warnings = append(rep.Warnings, "S3/MinIO não configurado: destaques não criados (o banner exige foto)")
		} else {
			for _, hs := range highlights {
				created, err := ensureHighlight(ctx, d, ids, hs)
				if err != nil {
					return rep, fmt.Errorf("destaque %q: %w", hs.input(d.Now()).Title, err)
				}
				if created {
					rep.HighlightsCreated++
				}
			}
		}
	}

	if d.Admin != nil {
		suspended, err := ensureSuspension(ctx, d, ids[firstAdminEmail], ids[suspendedEmail])
		if err != nil {
			return rep, fmt.Errorf("suspensão de %s: %w", suspendedEmail, err)
		}
		if suspended {
			rep.SuspensionsCreated++
		}
	}
	return rep, nil
}

// ensureSuspension suspende a conta de exemplo pelo AdminService, depois dos anúncios (um
// suspenso não publica). Cria uma suspensão já encerrada e uma atual, para o histórico e as
// "suspensões anteriores" terem o que mostrar. Quem já tem alguma suspensão no histórico é
// deixado como está: assim rodar de novo não repete, nem desfaz uma reativação feita pelo admin.
func ensureSuspension(ctx context.Context, d Deps, adminID, userID uuid.UUID) (bool, error) {
	detail, err := d.Users.AdminDetail(ctx, userID)
	if err != nil {
		return false, err
	}
	if len(detail.Suspensions) > 0 {
		return false, nil
	}
	if err := d.Admin.SuspendUser(ctx, adminID, userID, firstSuspensionReason); err != nil {
		return false, err
	}
	if err := d.Admin.ReactivateUser(ctx, adminID, userID, "Respondeu ao aviso."); err != nil {
		return true, err
	}
	return true, d.Admin.SuspendUser(ctx, adminID, userID, lastSuspensionReason)
}

// ensureReport denuncia pelo ReportService, com as mesmas regras de quem denuncia. Uma
// denúncia aberta da mesma pessoa no mesmo anúncio já é "existe" (ErrAlreadyReported): é
// assim que rodar de novo não duplica. O seed só enxerga as abertas: uma que o admin já
// resolveu volta na próxima execução. Anúncio que não está mais no ar (removido, apagado)
// fica sem denúncia, sem erro.
func ensureReport(ctx context.Context, d Deps, ids map[string]uuid.UUID, rs reportSeed) (bool, error) {
	listingID, found, err := listingIDByTitle(ctx, d, ids[rs.owner], rs.title)
	if err != nil || !found {
		return false, err
	}
	err = d.Reports.Report(ctx, ids[rs.reporter], listingID, service.ReportInput{Reason: rs.reason, Details: rs.details})
	if errors.Is(err, service.ErrAlreadyReported) || errors.Is(err, repository.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func listingIDByTitle(ctx context.Context, d Deps, ownerID uuid.UUID, title string) (uuid.UUID, bool, error) {
	for page := 1; ; page++ {
		res, err := d.Listings.Mine(ctx, ownerID, "", page)
		if err != nil {
			return uuid.Nil, false, err
		}
		for _, l := range res.Items {
			if l.Title == title {
				return l.ID, true, nil
			}
		}
		if !res.HasMore {
			return uuid.Nil, false, nil
		}
	}
}

func ensureUser(ctx context.Context, d Deps, acc Account) (uuid.UUID, bool, error) {
	u, err := d.Users.GetByEmail(ctx, acc.Email)
	if err == nil {
		// Conta já existente (rodada anterior que parou antes de confirmar, ou criada pela
		// API com o e-mail do seed) também fica confirmada; ConfirmEmail é idempotente.
		return u.ID, false, d.Users.ConfirmEmail(ctx, u.ID, d.Now())
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return uuid.Nil, false, err
	}
	if _, err := d.Auth.Register(ctx, service.RegisterInput{
		Name: acc.Name, Email: acc.Email, Password: Password, Phone: "11999990000",
		CEP: acc.CEP, Street: acc.Street, Number: "100", Neighborhood: acc.Neighborhood,
		City: acc.City, State: acc.State, TermsVersion: service.TermsVersion, AgeConfirmed: true,
	}); err != nil {
		return uuid.Nil, false, err
	}
	if u, err = d.Users.GetByEmail(ctx, acc.Email); err != nil {
		return uuid.Nil, false, err
	}
	// As contas de exemplo já nascem confirmadas: o seed não manda e-mail de confirmação.
	return u.ID, true, d.Users.ConfirmEmail(ctx, u.ID, d.Now())
}

func ensureListing(ctx context.Context, d Deps, ownerID uuid.UUID, ls listingSeed) (created bool, photos int, err error) {
	exists, err := hasTitle(ctx, d, ownerID, ls.input.Title)
	if err != nil || exists {
		return false, 0, err
	}
	l, err := d.Listings.Create(ctx, ownerID, ls.input)
	if err != nil {
		return false, 0, err
	}
	if len(ls.photos) > 0 && d.StorageEnabled {
		uploads := make([]service.PhotoUpload, 0, len(ls.photos))
		for _, name := range ls.photos {
			img, err := fotosFS.ReadFile("fotos/" + name)
			if err != nil {
				return true, 0, fmt.Errorf("foto %s: %w", name, err)
			}
			uploads = append(uploads, service.PhotoUpload{Body: bytes.NewReader(img), Size: int64(len(img))})
		}
		if _, err := d.Listings.AddPhotos(ctx, ownerID, l.ID, uploads); err != nil {
			return true, 0, err
		}
		photos = len(uploads)
	}
	switch ls.status {
	case domain.ListingPaused:
		_, err = d.Listings.SetStatus(ctx, ownerID, l.ID, domain.ListingPaused)
	case domain.ListingExpired:
		// Expirar é papel do job; aqui antecipamos o resultado para ter o caso na tela.
		l, err = d.ListingStore.GetByID(ctx, l.ID)
		if err == nil {
			l.Status = domain.ListingExpired
			l.ExpiresAt = d.Now().Add(-24 * time.Hour)
			err = d.ListingStore.Update(ctx, l)
		}
	}
	return true, photos, err
}

func hasTitle(ctx context.Context, d Deps, ownerID uuid.UUID, title string) (bool, error) {
	for page := 1; ; page++ {
		res, err := d.Listings.Mine(ctx, ownerID, "", page)
		if err != nil {
			return false, err
		}
		for _, l := range res.Items {
			if l.Title == title {
				return true, nil
			}
		}
		if !res.HasMore {
			return false, nil
		}
	}
}

// highlightSeed é um destaque de exemplo: quem pede, o conteúdo, as fotos (arquivos de fotos/)
// e se o admin do seed já o aprovou (senão fica aguardando aprovação). As datas são
// relativas ao momento em que o seed roda.
type highlightSeed struct {
	owner    string
	input    func(now time.Time) service.HighlightInput
	banner   string
	photos   []string
	approved bool
}

// highlights: um evento e uma divulgação já no ar por um tempo, e uma divulgação aguardando a
// aprovação (para a fila do painel ter o que mostrar). Os três ficam em Parque Cecap e
// vizinhos, longe das contas de demonstração.
var highlights = []highlightSeed{
	{owner: "morador@cecap.dev", banner: "sitio.jpg", photos: []string{"mesa.jpg"}, approved: true,
		input: func(now time.Time) service.HighlightInput {
			start := time.Date(now.Year(), now.Month(), now.Day()+10, 20, 0, 0, 0, saoPaulo)
			return service.HighlightInput{
				Kind: domain.HighlightEvent, Title: "Festa do bairro no Clube Recreativo",
				Location: "Clube Recreativo do Parque Cecap", TicketPrice: "Grátis",
				Description: "Música ao vivo, comidas e brincadeiras para a família toda. Traga uma cadeira.",
				LinkURL:     "https://exemplo.com.br/festa-do-bairro", StartsAt: &start,
			}
		}},
	{owner: "vizinho@cecap.dev", banner: "bolo.jpg", approved: true,
		input: func(now time.Time) service.HighlightInput {
			from, until := now.Add(-time.Hour), now.Add(30*24*time.Hour)
			return service.HighlightInput{
				Kind: domain.HighlightPromo, Title: "Bolos caseiros por encomenda",
				Summary:     "Bolos e tortas feitos na hora, com entrega no bairro.",
				Description: "Encomende com dois dias de antecedência. Sabores de bolo de pote, de festa e de café da tarde.",
				LinkURL:     "https://exemplo.com.br/bolos-caseiros", StartsAt: &from, EndsAt: &until,
			}
		}},
	{owner: "miriam@cecap.dev", banner: "livros.jpg",
		input: func(now time.Time) service.HighlightInput {
			from, until := now.Add(24*time.Hour), now.Add(21*24*time.Hour)
			return service.HighlightInput{
				Kind: domain.HighlightPromo, Title: "Aulas de reforço escolar",
				Summary:     "Reforço de matemática e português para o ensino fundamental.",
				Description: "Turmas pequenas, perto de casa. Primeira aula experimental sem custo.",
				LinkURL:     "https://exemplo.com.br/reforco-escolar", StartsAt: &from, EndsAt: &until,
			}
		}},
}

// saoPaulo é o fuso em que as datas do evento de exemplo são pensadas (Brasília, sem horário
// de verão).
var saoPaulo = time.FixedZone("BRT", -3*60*60)

func seedUpload(name string) (service.PhotoUpload, error) {
	img, err := fotosFS.ReadFile("fotos/" + name)
	if err != nil {
		return service.PhotoUpload{}, fmt.Errorf("foto %s: %w", name, err)
	}
	return service.PhotoUpload{Body: bytes.NewReader(img), Size: int64(len(img))}, nil
}

// ensureHighlight leva o destaque pelo HighlightService (rascunho, banner, fotos, envio e,
// se for o caso, aprovação do primeiro admin). Quem tem o título já tem o destaque (rodar de
// novo não duplica nem desfaz uma decisão do admin); uma execução que parou no meio continua
// de onde parou.
func ensureHighlight(ctx context.Context, d Deps, ids map[string]uuid.UUID, hs highlightSeed) (bool, error) {
	ownerID, now := ids[hs.owner], d.Now()
	in := hs.input(now)
	items, err := d.Highlights.Mine(ctx, ownerID)
	if err != nil {
		return false, err
	}
	var h domain.Highlight
	created := true
	for _, it := range items {
		if it.Title == in.Title {
			h, created = it, false
		}
	}
	if created {
		if h, err = d.Highlights.Create(ctx, ownerID, in); err != nil {
			return false, err
		}
	}
	if h.Status == domain.HighlightDraft {
		if h.BannerPhoto == nil {
			up, err := seedUpload(hs.banner)
			if err != nil {
				return created, err
			}
			if h, err = d.Highlights.SetBanner(ctx, ownerID, h.ID, up); err != nil {
				return created, err
			}
		}
		if len(hs.photos) > 0 && len(h.Photos) == 0 {
			var ups []service.PhotoUpload
			for _, name := range hs.photos {
				up, err := seedUpload(name)
				if err != nil {
					return created, err
				}
				ups = append(ups, up)
			}
			if h, err = d.Highlights.AddPhotos(ctx, ownerID, h.ID, ups); err != nil {
				return created, err
			}
		}
		if h, err = d.Highlights.Submit(ctx, ownerID, h.ID, true); err != nil {
			return created, err
		}
	}
	if hs.approved && h.Status == domain.HighlightPending {
		if _, err := d.Highlights.Approve(ctx, ids[firstAdminEmail], h.ID, h.UpdatedAt); err != nil {
			return created, err
		}
	}
	return created, nil
}
