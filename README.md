# VagasLume — API de gestão de vagas

[![Go CI](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml/badge.svg)](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml)

API REST de gestão e descoberta de oportunidades em Go. Mantém vagas manuais e importa snapshots públicos do Greenhouse por comando, com persistência relacional, documentação interativa e exemplo RAG.

**Go · Gin · GORM · PostgreSQL · SQLite · Docker Compose · Swagger/OpenAPI · Python/RAG**

## Como funciona

O cliente envia uma requisição HTTP com os dados de uma vaga. O Gin encaminha a chamada ao handler responsável, que valida a entrada e utiliza GORM para persistir ou consultar o registro. A API retorna uma resposta JSON.

![Fluxo visual de cadastro de uma vaga desde a requisição até o banco](assets/cadastro-vaga.svg)

O exemplo usa PostgreSQL em Docker. Quando a variável `DATABASE_URL` está ausente, a inicialização utiliza o SQLite local.

## Arquitetura

```mermaid
flowchart TB
    client["Cliente HTTP / Swagger UI"]
    subgraph app["Aplicação Go · VagasLume"]
        direction TB
        router["Gin · rotas e middleware"]
        handlers["Handlers · validação e CRUD"]
        config["Config · conexão e migração"]
        orm["GORM · persistência"]
        worker["Goroutine · logs de criação"]
        metrics["Health check e métricas HTTP"]
        router --> handlers
        router --> metrics
        handlers --> orm
        config --> orm
        handlers -.->|"Canal de eventos em memória"| worker
    end
    subgraph postgres["PostgreSQL via Docker Compose"]
        db[("PostgreSQL 17")]
        data[("Volume persistente")]
        db --- data
    end
    sqlite[("SQLite local")]
    client -->|"HTTP / JSON"| router
    orm -->|"DATABASE_URL definida"| db
    orm -->|"Sem DATABASE_URL"| sqlite
    metrics -.->|"Verifica conexão"| orm
```

| Componente | Responsabilidade |
| --- | --- |
| Router/Gin | Roteamento versionado, métricas, cabeçalhos HTTP e limite de corpo da requisição |
| Handlers | Validação dos campos, execução das operações CRUD e respostas JSON |
| `api-vagas sync` | Lê um quadro Greenhouse e sincroniza um snapshot completo por quadro |
| Config e GORM | Inicializar banco, migrar o esquema e executar operações de persistência |
| Canal de eventos | Encaminhar IDs de vagas criadas a uma goroutine que registra logs, sem bloquear a requisição |
| Swagger e endpoints operacionais | Documentação interativa, saúde do banco e contador de requisições |

O canal de eventos possui capacidade de 64 itens e é usado para registro de atividade em memória. Se estiver cheio, o evento é descartado e o cadastro continua.

## Modelagem de dados

O modelo `Opening` representa uma vaga. O GORM migra a tabela `openings` de forma aditiva e mantém os metadados de criação, atualização e exclusão lógica. Vagas manuais usam `Source=manual`; as importadas guardam quadro e ID externos, sem copiar a descrição do anúncio. `Active` indica se apareceu no último snapshot completo.

```mermaid
erDiagram
    OPENINGS {
        bigint id PK
        timestamp created_at
        timestamp updated_at
        timestamp deleted_at "Exclusão lógica"
        text role
        text company
        text location "Nullable for imported rows"
        boolean remote "Nullable when source is unknown"
        text link
        bigint salary "Nullable when source omits it"
        text source
        text board "Nullable for manual rows"
        text external_id "Nullable for manual rows"
        boolean active
        timestamp published_at
        timestamp source_updated_at
    }
```

A criação exige cargo, empresa, localização, link, indicação de trabalho remoto e salário positivo. Links manuais novos ou alterados devem ser URLs HTTP ou HTTPS absolutas sem credenciais. A coleta aceita somente HTTPS. Confira o domínio antes de abrir um link. O ID é gerado pelo banco e usado nas consultas, atualizações e exclusões. A exclusão lógica mantém o registro no banco e o retira das consultas normais do GORM.

O comando `sync` aceita campos opcionais ausentes como nulos. Ele atualiza por `(source, board, external_id)`, preserva o ID e a primeira observação, e fecha sem exclusão lógica apenas as vagas que sumiram de um snapshot completo e não vazio. A API não permite editar ou apagar vagas externas; devolve 409. Um sync repetido não cria duplicatas.

Veja o [modelo Go](schemas/opening.go) e as [regras de entrada](handler/request.go).

## Fluxo de criação de vaga

```mermaid
sequenceDiagram
    actor C as Cliente
    participant R as Gin / Handler
    participant O as GORM
    participant DB as Banco de dados
    participant E as Canal de eventos
    participant W as Goroutine de logs

    C->>R: POST /api/v1/opening
    R->>R: Interpretar e validar corpo JSON
    alt Entrada inválida
        R-->>C: HTTP 400
    else Entrada válida
        R->>O: Create(opening)
        O->>DB: INSERT
        alt Erro de persistência
            DB-->>O: Erro
            O-->>R: Erro
            R-->>C: HTTP 500
        else Vaga criada
            DB-->>O: Registro com ID
            O-->>R: Vaga persistida
            R-)E: Tentativa de enviar ID
            Note over R,E: Envio não bloqueante.<br/>Se o canal estiver cheio, descarta.
            E-)W: Quando disponível, registra atividade
            R-->>C: HTTP 200 com data
        end
    end
```

## Consulta de vagas com IA generativa (RAG)

O [exemplo em Python](examples/rag) percorre todas as páginas de `/openings` por `next_cursor`, recupera dados do catálogo e gera resposta com um modelo local via Ollama. As vagas recuperadas são retornadas como fontes; valores nulos são ignorados na busca.

```mermaid
flowchart LR
    question["Pergunta do usuário"] --> search["Recuperação lexical"]
    api["GET /api/v1/openings"] --> search
    search -->|"Até 3 vagas relevantes"| prompt["Contexto com fontes"]
    prompt --> ollama["Ollama · modelo local"]
    ollama --> response["Resposta e registros de origem"]
    search -->|"Sem resultados"| empty["Retorno sem geração"]
```

Os testes cobrem recuperação e construção do contexto com um gerador simulado. A execução com o modelo depende da instalação local do Ollama e de um modelo disponível.

## Importar quadro Greenhouse

Configure o quadro que você tem autorização para consultar e sincronize pelo mesmo banco que a API usa:

```bash
GH_BOARD=greenhouse GH_COMPANY=Greenhouse go run . sync
GH_BOARD=greenhouse GH_COMPANY=Greenhouse go run . sync
```

Para importar no PostgreSQL do Compose em vez do SQLite local, suba o projeto e use `docker compose run --rm -e GH_BOARD=greenhouse -e GH_COMPANY=Greenhouse api sync`. No cron, após confirmar a autorização do quadro, um exemplo diário é `15 8 * * * cd /caminho/api-vagas && docker compose run --rm -e GH_BOARD=greenhouse -e GH_COMPANY=Greenhouse api sync`. Verifique o prazo indicado em caso de 429 antes da próxima execução. Para buscar anúncios que mencionem o Brasil, tente o quadro autorizado `gitlab` com empresa `GitLab` e consulte `/api/v1/openings?company=GitLab&location=Brazil`. A disponibilidade varia.

O comando imprime um resumo JSON com total, criadas, atualizadas, inalteradas, reativadas e encerradas. HTTP 429 retorna `Retry-After` no erro e não repete a consulta automaticamente. Um snapshot vazio é recusado para proteger o catálogo. Acesso público ao endpoint não concede por si só direito de republicar; mantenha só metadados mínimos, atribuição/origem e link do anúncio. O teste local usa respostas sintéticas e não representa vagas reais.

## Executar localmente

Com Docker e Compose:

```bash
docker compose up --build -d --wait
```

A aplicação utiliza PostgreSQL, migração automática e armazenamento em volume persistente. As credenciais do Compose são para desenvolvimento local.

A execução direta escuta em `127.0.0.1:8080`. Somente o Compose define `VAGAS_CONTAINER=1` para escutar nas interfaces internas do container e publica a porta em `127.0.0.1`. Não use essa variável no host nem execute o container em modo de rede do host. A API aceita endereços locais no cabeçalho Host e bloqueia escritas de navegador de outra origem. Escritas manuais exigem `Authorization: Bearer <token>` e a variável `VAGAS_ADMIN_TOKEN`; se estiver ausente ou vazia, POST, PUT e DELETE retornam 401 sem gravar. Leituras, health, métricas, Swagger e o comando `sync` não usam esse token. Mantenha a API local; esse token não substitui autenticação de usuários nem TLS para exposição pública.

Para executar em Go com SQLite, sem Docker, instale a versão indicada em `go.mod` e um compilador C para o driver SQLite.

```bash
go mod tidy
export VAGAS_ADMIN_TOKEN="$(openssl rand -hex 32)"
make run
```

Para Compose, exporte `VAGAS_ADMIN_TOKEN` antes de `docker compose up`; o Compose passa a variável ao serviço sem valor padrão. Gere o token fora do repositório e não use `set -x`. Para rotacionar, gere um novo token, atualize o ambiente e reinicie a aplicação/container; o token anterior deixa de funcionar. Para desativar escritas, remova/esvazie a variável e reinicie.

| Recurso | Endereço |
| --- | --- |
| Swagger UI | [localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html) |
| Health check | [localhost:8080/health](http://localhost:8080/health) |
| Métricas HTTP | [localhost:8080/metrics](http://localhost:8080/metrics) |

## Exemplo prático da API

Cadastre uma vaga fictícia e consulte o catálogo.

```bash
curl -fsS -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $VAGAS_ADMIN_TOKEN" \
  -d '{"role":"Developer","company":"Demo","location":"Remote","remote":true,"link":"https://example.org","salary":1000}' \
  http://localhost:8080/api/v1/opening

curl -fsS http://localhost:8080/api/v1/openings

curl -fsS 'http://localhost:8080/api/v1/openings?q=developer&company=Demo&location=Remote&modality=remote&limit=1'
curl -fsS 'http://localhost:8080/api/v1/openings?q=go+platform&match=all&company=Demo'
curl -fsS 'http://localhost:8080/api/v1/openings?source=greenhouse&limit=20'
```

A listagem retorna `message`, um array `data` e `next_cursor` (string ou `null`). Os campos da vaga preservam nomes PascalCase como `ID`, `Role` e `ExternalID`; filtros podem ser combinados. Passe o cursor da resposta seguinte mantendo os outros filtros. Respostas de erro têm `message` e `errorCode` numérico. A busca `q` existente continua fazendo correspondência literal de substring em cargo ou empresa. Opcionalmente, `match=all` exige `q` e procura cada termo separado por espaços; cada termo pode aparecer no cargo ou na empresa, inclusive em campos diferentes. São aceitos de 1 a 8 termos. Outros valores de `match`, parâmetros repetidos e mais de 8 termos retornam 400. `%`, `_` e barra invertida em `q` são tratados literalmente. O filtro opcional `source` aceita `manual` ou `greenhouse`; sem ele, ambas as origens aparecem. Valor vazio, desconhecido ou repetido retorna 400. `source` combina com `match`, demais filtros e cursor.

### Endpoints

Todos os endpoints de vagas usam o prefixo `/api/v1`.

| Método | Rota | Operação |
| --- | --- | --- |
| POST | `/opening` | Cadastrar vaga |
| GET | `/opening?id=<id>` | Consultar vaga |
| GET | `/openings` | Listar vagas |
| PUT | `/opening?id=<id>` | Atualizar vaga |
| DELETE | `/opening?id=<id>` | Excluir vaga |

## Estrutura do projeto

| Diretório | Conteúdo |
| --- | --- |
| `config/` | Conexão de banco e logging |
| `router/` | Rotas, ciclo de vida do servidor e métricas |
| `handler/` | Operações CRUD, validação, respostas e testes |
| `schemas/` | Modelo de vaga |
| `docs/` | Swagger gerado |
| `assets/` | Diagrama visual de cadastro de vaga |
| `examples/rag/` | Demonstração RAG e seus testes |

## Testes e integração contínua

Execute `bash scripts/test-postgres.sh` com Docker e OpenSSL para testar atualização, repetição, falha parcial, encerramento e reativação com anúncios sintéticos. Ele cria seu próprio PostgreSQL 17 em memória numa porta aleatória de 127.0.0.1 e o remove ao sair. A suíte comum usa SQLite e só executa esse caso PostgreSQL quando recebe `VAGAS_TEST_PG_PORT` do script.

O [GitHub Actions](https://github.com/PataroLucas/api-vagas/actions) roda a cada push e pull request. Valida Go, `go vet`, RAG, Swagger regenerado e a API em Docker com PostgreSQL descartável, incluindo token, busca e filtro de origem. Após os testes, disponibiliza o binário Linux `api-vagas-linux` como artefato da execução.

```bash
go test ./...
go vet ./...
python3 -m unittest discover -s examples/rag
```

Para regenerar o Swagger, instale o `swag` CLI com `go install github.com/swaggo/swag/cmd/swag@v1.16.6` e execute `make docs`. Veja o [Makefile](makefile) para outros comandos.

## Escopo do protótipo

Projeto de portfólio com dados fictícios. A API ainda precisa de autenticação e TLS para exposição pública. O assistente RAG consulta vagas e disponibiliza fontes, sem tomar decisões de contratação.

Licença [MIT](LICENSE).
