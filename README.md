# VagasLume — API de gestão de vagas

[![Go CI](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml/badge.svg)](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml)

API REST de gestão de oportunidades de emprego em Go, com operações CRUD, persistência relacional, documentação interativa e um exemplo de consulta de vagas com IA generativa.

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
| Config e GORM | Inicializar banco, migrar o esquema e executar operações de persistência |
| Canal de eventos | Encaminhar IDs de vagas criadas a uma goroutine que registra logs, sem bloquear a requisição |
| Swagger e endpoints operacionais | Documentação interativa, saúde do banco e contador de requisições |

O canal de eventos possui capacidade de 64 itens e é usado para registro de atividade em memória. Se estiver cheio, o evento é descartado e o cadastro continua.

## Modelagem de dados

O modelo `Opening` representa uma vaga. O GORM cria a tabela `openings` e mantém os metadados de criação, atualização e exclusão lógica.

```mermaid
erDiagram
    OPENINGS {
        bigint id PK
        timestamp created_at
        timestamp updated_at
        timestamp deleted_at "Exclusão lógica"
        text role
        text company
        text location
        boolean remote
        text link
        bigint salary
    }
```

A criação exige cargo, empresa, localização, link, indicação de trabalho remoto e salário positivo. O ID é gerado pelo banco e usado nas consultas, atualizações e exclusões. A exclusão lógica mantém o registro no banco e o retira das consultas normais do GORM.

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

O [exemplo em Python](examples/rag) demonstra recuperação de dados do catálogo seguida de geração de resposta com um modelo local via Ollama. As vagas recuperadas são retornadas como fontes.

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

## Executar localmente

Com Docker e Compose:

```bash
docker compose up --build -d --wait
```

A aplicação utiliza PostgreSQL, migração automática e armazenamento em volume persistente. As credenciais do Compose são para desenvolvimento local.

Para executar em Go com SQLite, sem Docker, instale a versão indicada em `go.mod` e um compilador C para o driver SQLite.

```bash
go mod tidy
make run
```

| Recurso | Endereço |
| --- | --- |
| Swagger UI | [localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html) |
| Health check | [localhost:8080/health](http://localhost:8080/health) |
| Métricas HTTP | [localhost:8080/metrics](http://localhost:8080/metrics) |

## Exemplo prático da API

Cadastre uma vaga fictícia e consulte o catálogo.

```bash
curl -fsS -H 'Content-Type: application/json' \
  -d '{"role":"Developer","company":"Demo","location":"Remote","remote":true,"link":"https://example.org","salary":1000}' \
  http://localhost:8080/api/v1/opening

curl -fsS http://localhost:8080/api/v1/openings
```

A resposta de sucesso possui os campos `message` e `data`. Respostas de erro possuem `message` e `errorCode`.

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

O [GitHub Actions](https://github.com/PataroLucas/api-vagas/actions) executa os testes Go, `go vet`, os testes do exemplo RAG, o build de Docker e um teste com a API e PostgreSQL, verificando saúde, métricas, criação e listagem de vagas.

```bash
go test ./...
go vet ./...
python3 -m unittest discover -s examples/rag
```

Para regenerar o Swagger, instale o `swag` CLI com `go install github.com/swaggo/swag/cmd/swag@v1.16.6` e execute `make docs`. Veja o [Makefile](makefile) para outros comandos.

## Escopo do protótipo

Projeto de portfólio com dados fictícios. A API ainda precisa de autenticação e TLS para exposição pública. O assistente RAG consulta vagas e disponibiliza fontes, sem tomar decisões de contratação.

Licença [MIT](LICENSE).
