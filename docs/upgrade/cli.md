# CLI e painel local

Configure os [perfis](postgresql.md). Use `--config caminho/upgrade.yaml` para selecionar outro arquivo. Substitua os IDs abaixo pelos valores retornados.

```sh
migrate upgrade inspect --source antigo
migrate upgrade analyze --source antigo --target novo --strategy logical
migrate upgrade plan --source antigo --target novo --strategy logical
migrate upgrade plan show UP-ID
migrate upgrade check UP-ID
migrate upgrade execute UP-ID --confirm UP-ID --writes-stopped
migrate upgrade status OP-ID
migrate upgrade validate OP-ID
migrate upgrade verify-backup OP-ID
migrate upgrade report OP-ID --format markdown
migrate upgrade report OP-ID --format json
```

Para o modo físico, planeje com `--strategy physical` e acrescente `--confirm-stop UP-ID` ao executar. Isso autoriza parar ambos os clusters. Para solicitar interrupção em outro terminal, use `migrate upgrade cancel OP-ID`. Leia [recuperação](backup-recovery.md) antes de cancelar.

## Painel e API

Defina MIGRATEX_ADMIN_TOKEN com um segredo aleatório de pelo menos 32 caracteres. Execute `migrate upgrade serve --port 8787` e abra http://127.0.0.1:8787/. Informe o token. Após recarregar, autentique-se e busque o ID salvo. Não exponha o servidor HTTP na rede.

Use Authorization Bearer em todas as rotas sob /api/upgrades/. GET profiles lista os aliases. POST inspect, analyze ou plans recebe JSON como `{"Origem":"antigo","Destino":"novo","Estrategia":"logical"}`. POST plans/{id}/check recebe {}. POST plans/{id}/execute recebe `{"Confirmacao":{"Plano":"UP-ID","EscritasSuspensas":true}}` e exige Parada com o mesmo ID no modo físico.

Consulte a tarefa assíncrona via GET jobs/{id}. Guarde o ID da operação assim que disponível. Tarefas são temporárias em memória. GET plans/{id} e GET operations/{id} recuperam registros persistidos. Use POST operations/{id}/validate ou /cancel com {} e GET operations/{id}/report?format=json para exportação.
