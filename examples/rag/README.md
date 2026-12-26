# Assistente de consulta de vagas com RAG

Exemplo em Python de recuperação lexical de vagas pela API e geração de resposta com
um modelo local via Ollama. A resposta acompanha os registros recuperados como fontes.
Não utiliza dados de candidatos e não toma decisões de contratação.
Use dados de demonstração; respostas geradas devem ser conferidas com as fontes.
O cliente percorre `next_cursor` até `null`; respostas antigas sem esse campo continuam
sendo lidas como uma única página. Valores nulos não viram termos de busca.

Com VagasLume e Ollama em execução, e um modelo já instalado localmente:
```bash
python examples/rag/assistant.py "Desenvolvedor Go remoto" --model NOME_DO_MODELO
cd examples/rag
python -m unittest
```

É possível passar filtros explícitos à API. `--q` não é inferido da pergunta; `--match all` exige `--q`. Os filtros são repetidos em cada página enquanto o cursor avança:

```bash
python examples/rag/assistant.py "Quais vagas combinam?" --model NOME_DO_MODELO \
  --q "go platform" --match all --source greenhouse
```

`--source` aceita `manual` ou `greenhouse`. Sem as opções, o cliente mantém a consulta anterior com `limit=100` e percorre todas as páginas.

Os testes verificam recuperação, paginação e ciclos de cursor, fontes e encaminhamento do
contexto para o gerador com modelo simulado.
