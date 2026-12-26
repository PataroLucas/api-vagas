# VagasLume — API de gestão de vagas

[![Go CI](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml/badge.svg)](https://github.com/PataroLucas/api-vagas/actions/workflows/ci.yml)

API REST de gestão e descoberta de oportunidades em Go. Mantém vagas manuais e importa snapshots públicos do Greenhouse por comando, com persistência relacional, documentação interativa e exemplo RAG.

**Go · Gin · GORM · PostgreSQL · SQLite · Docker Compose · Swagger/OpenAPI · Python/RAG**

## Como funciona

1. **Cadastro manual.** A API valida os dados da vaga e grava no catálogo. Para criar, editar ou excluir, o cliente precisa apresentar o token administrativo.
2. **Importação Greenhouse.** O comando `sync` lê um quadro por vez e atualiza o catálogo pelo ID externo. A origem e o link do anúncio ficam disponíveis na API.
3. **Consulta.** A API lista vagas ativas com filtros, busca e paginação. O cliente RAG usa essa mesma listagem e apresenta as vagas recuperadas como fontes.

![Fluxo visual de cadastro de uma vaga desde a requisição até o banco](assets/cadastro-vaga.svg)

O Gin recebe as requisições e o GORM persiste os registros. Com Docker Compose, a API usa PostgreSQL. Na execução direta, quando `DATABASE_URL` está ausente, o banco é o SQLite em `db/main.db` no diretório de execução.

## Executar localmente

### Opção 1 — Docker Compose e PostgreSQL

Na raiz do repositório, use Docker, Compose e OpenSSL. Gere o token e suba a API no mesmo terminal em que pretende rodar as consultas abaixo.

```bash
export VAGAS_ADMIN_TOKEN="$(openssl rand -hex 32)"
docker compose up --build -d --wait
curl -q --noproxy '*' -fsS http://127.0.0.1:8080/health
```

A API migra o banco ao iniciar. O Compose guarda os dados em um volume e publica a API em `127.0.0.1:8080`. Se a porta estiver ocupada, defina `API_PORT` antes de subir e ajuste as URLs. Para encerrar e preservar os dados, rode `docker compose down`.

### Opção 2 — Go e SQLite

Use a versão do Go indicada em [go.mod](go.mod), um compilador C para o SQLite e OpenSSL. Rode na raiz do repositório. A API fica em primeiro plano; use outro terminal para consultar, ou `Ctrl+C` para encerrar.

```bash
unset DATABASE_URL VAGAS_CONTAINER
export VAGAS_ADMIN_TOKEN="$(openssl rand -hex 32)"
go run .
```

O processo escuta em `127.0.0.1:8080`. Para executar os exemplos de escrita em outro terminal, use o mesmo valor de `VAGAS_ADMIN_TOKEN` definido ao iniciar a API. Quando esse valor está vazio na API, `POST`, `PUT` e `DELETE` retornam `401`. Consultas, Swagger, health e métricas continuam disponíveis. Para trocar o token, atualize a variável e reinicie a API ou recrie o serviço do Compose. Use o catálogo em loopback.

| Recurso | Endereço |
| --- | --- |
| Swagger UI | [localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html) |
| Health check | [localhost:8080/health](http://localhost:8080/health) |
| Métricas HTTP | [localhost:8080/metrics](http://localhost:8080/metrics) |

## Exemplo prático da API

Cadastre uma vaga fictícia e consulte o catálogo.

```bash
curl -q --noproxy '*' -fsS -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $VAGAS_ADMIN_TOKEN" \
  -d '{"role":"Go Developer","company":"Demo Platform","location":"Remote","remote":true,"link":"https://example.org/jobs/go","salary":1000}' \
  http://127.0.0.1:8080/api/v1/opening

curl -q --noproxy '*' -fsS --get 'http://127.0.0.1:8080/api/v1/openings' \
  --data-urlencode 'q=go platform' \
  --data-urlencode 'match=all' \
  --data-urlencode 'source=manual' \
  --data-urlencode 'limit=20'
```

O exemplo encontra `go` no cargo e `platform` na empresa. Sem `match=all`, `q` é procurado como trecho literal em um dos campos. O modo `all` exige de 1 a 8 termos. Os filtros podem ser combinados com `company`, `location`, `modality`, `seniority` e datas de publicação (`from` e `to`). Sem `source`, a API mostra ambas as origens.

A resposta inclui `data`, com campos como `ID`, `Role` e `Source`, e `next_cursor`. Se o cursor for uma string, repita a consulta com `cursor=<valor>` e os mesmos filtros. `null` indica o fim. Parâmetros vazios, repetidos ou inválidos recebem `400`.

### Endpoints

Todos os endpoints de vagas usam o prefixo `/api/v1`.

| Método | Rota | Operação |
| --- | --- | --- |
| POST | `/opening` | Cadastrar vaga |
| GET | `/opening?id=<id>` | Consultar vaga |
| GET | `/openings` | Listar vagas |
| PUT | `/opening?id=<id>` | Atualizar vaga |
| DELETE | `/opening?id=<id>` | Excluir vaga |

## Importar quadro Greenhouse

Defina `GH_BOARD` como o identificador público do quadro que você tem autorização para usar. Em `GH_COMPANY`, informe o nome da empresa que deve aparecer no catálogo. Execute o comando a partir do mesmo diretório e com a mesma configuração de banco da API.

```bash
GH_BOARD=seu-quadro GH_COMPANY='Sua empresa' go run . sync
```

Para usar o PostgreSQL do Compose, suba o projeto e rode `docker compose run --rm -e GH_BOARD=seu-quadro -e GH_COMPANY='Sua empresa' api sync`. Depois consulte `GET /api/v1/openings?source=greenhouse`. Em caso de `429`, espere o prazo informado antes de tentar de novo.

O comando imprime um resumo JSON com total, criadas, atualizadas, inalteradas, reativadas e encerradas. HTTP 429 retorna `Retry-After` no erro e não repete a consulta automaticamente. Um snapshot vazio é recusado para proteger o catálogo. Acesso público ao endpoint não concede por si só direito de republicar; mantenha só metadados mínimos, atribuição/origem e link do anúncio. O teste local usa respostas sintéticas e não representa vagas reais.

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

Com a API e o Ollama rodando, use um modelo que já esteja instalado. O exemplo utiliza a vaga manual criada acima.

```bash
python3 examples/rag/assistant.py 'Quais vagas Go estão disponíveis?' \
  --model NOME_DO_MODELO --q 'go platform' --match all --source manual
```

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

## Estrutura do projeto

| Diretório | Conteúdo |
| --- | --- |
| `config/` | Conexão de banco e logging |
| `router/` | Rotas, ciclo de vida do servidor e métricas |
| `handler/` | Operações CRUD, validação, respostas e testes |
| `schemas/` | Modelo de vaga |
| `greenhouse/` e `syncer/` | Leitura do quadro e atualização do catálogo a partir do snapshot |
| `docs/` | Swagger gerado |
| `assets/` | Diagrama visual de cadastro de vaga |
| `examples/rag/` | Demonstração RAG e seus testes |

## Testes e integração contínua

Execute `bash scripts/test-postgres.sh` com Docker e OpenSSL para testar atualização, repetição, falha parcial, encerramento e reativação com anúncios sintéticos. Ele cria seu próprio PostgreSQL 17 em memória numa porta aleatória de 127.0.0.1 e o remove ao sair. A suíte comum usa SQLite e só executa esse caso PostgreSQL quando recebe `VAGAS_TEST_PG_PORT` do script.

Na primeira sincronização, o GORM pode registrar `record not found` ao procurar uma vaga que ainda será inserida. Use o resultado `PASS` ou `FAIL` do teste para verificar a execução.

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
