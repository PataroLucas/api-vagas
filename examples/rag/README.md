# Assistente de consulta de vagas com RAG

Exemplo em Python de recuperação lexical de vagas pela API e geração de resposta com
um modelo local via Ollama. A resposta acompanha os registros recuperados como fontes.
Não utiliza dados de candidatos e não toma decisões de contratação.
Use dados de demonstração; respostas geradas devem ser conferidas com as fontes.

Com VagasLume e Ollama em execução, e um modelo já instalado localmente:
```bash
python examples/rag/assistant.py "Desenvolvedor Go remoto" --model NOME_DO_MODELO
cd examples/rag
python -m unittest
```
Os testes verificam recuperação, fonte e encaminhamento do contexto para o gerador com modelo simulado.
