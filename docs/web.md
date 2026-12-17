# MigrateX Web

O servidor atende uma instalação local PostgreSQL. A interface React usa a API Go e não recebe DSNs. A CLI e o painel de `migrate upgrade serve` continuam independentes.

## Compilar e executar

Na raiz, use Go 1.27.5, Node.js e npm. A implementação foi testada com Node 26. Os artefatos do Vite ficam em web/dist.

```sh
npm --prefix web ci
npm --prefix web run build
go build -o bin/server ./cmd/migratex-server
```

No Windows use `go build -o bin/server.exe ./cmd/migratex-server`. Mantenha o diretório de trabalho na raiz do projeto.

Forneça as variáveis por um gerenciador de segredos. Para gerar chaves em um primeiro ensaio com PowerShell, sem gravar valores no código ou no histórico de comandos, use

```powershell
$env:MIGRATEX_KEY = node -p "require('crypto').randomBytes(32).toString('hex')"
$env:MIGRATEX_ADMIN_TOKEN = node -p "require('crypto').randomBytes(32).toString('hex')"
$env:MIGRATEX_READ_TOKEN = node -p "require('crypto').randomBytes(32).toString('hex')"
$env:MIGRATEX_ADMIN_TOKEN | Set-Clipboard
.\bin\server.exe
```

Guarde a chave em cofre antes de fechar a sessão. **Reutilize MIGRATEX_KEY a cada inicialização.** Perder a chave torna as senhas armazenadas inacessíveis. Cole o token em http://127.0.0.1:8790/ e limpe a área de transferência. O token de leitura é opcional. Use segredos diferentes. O navegador mantém o token apenas em memória. Após recarregar, entre novamente para recuperar a página e a execução pela URL.

Para desenvolvimento, execute também `npm --prefix web run dev` e abra http://127.0.0.1:5173/. Não exponha o servidor ou o proxy na rede.

## Operação

1. Cadastre um perfil em Conexões e clique em Testar. Use SSL verify-full para servidores remotos. O modo sem TLS exige um endereço IP de loopback. Os nomes de conexão são aliases simples sem espaços. A senha precisa ser reinformada ao trocar host, porta, usuário ou SSL.
2. Consulte o Explorador para verificar os objetos e relacionamentos. As definições de tabelas são aproximações. A árvore limita a 100 itens por grupo filtrado, o diagrama a 24 tabelas e o catálogo a 5 mil relações. As estimativas vêm das estatísticas do PostgreSQL.
3. Para migrations, inicialize o projeto com `migrate init`. O servidor lê migratex.yaml, usa o perfil selecionado e aplica o schema padrão ao search_path. Crie pares pelo console e edite o SQL no repositório. Revise o SQL antes de aplicar ou reverter uma versão. A validação somente leitura não cria o histórico. Baseline e repair exigem verificar o banco manualmente.
4. Em Comparar schemas, escolha os dois bancos e schemas. A comparação é textual e conservadora. O plano executável contém apenas novas colunas opcionais simples no fim de tabelas existentes. A API recalcula os passos e a assinatura na confirmação. O resultado registra hashes de corpos SQL. Diferenças de qualificadores de schema podem exigir revisão manual.
5. Em Transferências, selecione tabelas equivalentes em ordem de dependência. Suspenda escritas e alterações estruturais nas duas pontas. O serviço usa COPY em fluxo, um snapshot de origem, uma transação no destino, lock exclusivo e conferência de contagem. Não transfere sequências, não desabilita gatilhos e não reconcilia conflitos. Verifique permissões, RLS, efeitos externos dos gatilhos e sequências antes da troca. Destino ocupado interrompe a execução.
6. Para Atualizações, configure [upgrade.yaml](upgrade/postgresql.md). Os aliases de servers devem coincidir com os nomes cadastrados. Mantenha dsn_env para a CLI. A interface usa a conexão do cofre e preserva caminhos e regras definidos pelo administrador no YAML. Nenhum caminho de executável é aceito do navegador. Leia [as restrições físicas e lógicas](upgrade/limitations.md).
7. Em Operações, abra o ID para acompanhar eventos via SSE. Em Relatórios, filtre e exporte CSV ou abra o registro individual para JSON e Markdown. O histórico de upgrades também inclui execuções da CLI no mesmo diretório de estado.

## API local

Envie Authorization com Bearer e o token. O servidor exige o host 127.0.0.1:8790. Erros de requisição usam HTTP 4xx/5xx com o campo erro. Tarefas aceitas retornam HTTP 202 com ID. Acompanhe o estado até Fim. A resposta inicial não confirma sucesso.

| Método e caminho | Uso |
|---|---|
| GET /api/session | Perfil administrativo ou leitura |
| GET /api/dashboard/summary | Bancos testados, upgrades, últimas validações |
| GET, POST /api/connections | Listar ou cadastrar perfil |
| PUT, DELETE /api/connections/{id} | Substituir perfil ou excluir com X-Confirmar igual ao nome |
| POST /api/connections/{id}/test | Verificar conexão e versão |
| GET /api/databases/{id}?schema=public | Catálogo, restrito ao administrador |
| GET /api/migrations?id=ID | Estado, histórico e, para administrador, SQL |
| POST /api/migrations | Criar par com o campo Nome |
| GET /api/upgrades | Histórico do Upgrade Manager |
| POST /api/operations | Iniciar tarefa administrativa |
| GET /api/operations | Últimas mil operações web |
| GET /api/operations/{id} | Estado, eventos e resultado |
| GET /api/operations/{id}/events | Fluxo SSE autenticado |
| POST /api/operations/{id}/cancel | Solicitar interrupção de transferência, inspeção, comparação ou planejamento |
| GET /api/audit | Últimas 200 alterações administrativas registradas |

Exemplo de comparação

```json
{"Tipo":"comparar","Origem":"ID_A","Destino":"ID_B","EsquemaOrigem":"public","EsquemaDestino":"public"}
```

Os tipos disponíveis são comparar, aplicar, transferir, up, down, baseline, repair-applied, repair-pending, validar, inspecionar, planejar, conferir, upgrade, revalidar e backup. Para alterações, Confirmacao deve corresponder ao nome do perfil afetado. Up e down exigem Versao e Plano com o checksum da direção. Aplicar exige a assinatura devolvida pela comparação. Transferir recebe Tabelas em ordem. Upgrade exige o ID do Plano e Suspensas verdadeiro. Para parada física, Parada deve repetir o ID do plano.

## Segurança e recuperação

O servidor usa dois papéis por token. O administrador controla todos os perfis e operações. O leitor consulta metadados de conexão, histórico e resultados, sem acesso ao catálogo completo, arquivos SQL ou auditoria. Essas funções não identificam pessoas. Não use o console como serviço público ou multiusuário.

As senhas são criptografadas com AES-256-GCM e vinculadas ao ID. Metadados, relatórios, logs e backups podem revelar informações do ambiente. Proteja os diretórios com ACLs. Use objetos, scripts e servidores confiáveis. Não inclua segredos em identificadores, comentários ou SQL. O serviço não avalia semanticamente conteúdos arbitrários para remover todos os dados sensíveis.

Execute uma instância por diretório. O servidor serializa tarefas web e alterações de cadastro. A CLI e outros clientes não participam dessa fila. Não inicie trabalhos externos conflitantes. O limite geral é duas horas. O serviço pode marcar uma interrupção como RecoveryRequired mesmo quando o PostgreSQL desfez a transação. Confirme o estado antes de reexecutar.

Para backup administrativo, encerre operações, pare o processo e copie .migratex-web, a configuração, migrations e o diretório de upgrades para armazenamento seguro. Guarde a chave separadamente. Ensaie a restauração em diretório isolado com a mesma chave. O início do servidor sinaliza execuções interrompidas. Não há retomada automática.

## Validação

```sh
go test ./...
MIGRATEX_WEB_E2E=1 go test -count=1 ./internal/api
npm --prefix web test
```

O ensaio de API requer Docker com PostgreSQL 17 descartável. O Playwright exige o binário compilado em bin/server ou bin/server.exe, web/dist, Chrome e porta 8790 livre. Consulte também os [testes reais de upgrade](upgrade/limitations.md).

## Imagem local Linux

A imagem usa a distribuição oficial PostgreSQL 18 para incluir utilitários de cliente, sem iniciar um banco interno PostgreSQL. Compile os artefatos na arquitetura da máquina Docker.

```sh
npm --prefix web ci
npm --prefix web run build
CGO_ENABLED=0 GOOS=linux go build -o bin/migratex-server-linux ./cmd/migratex-server
docker build -f Dockerfile.web -t migratex-web:local .
docker run --rm --network host \
  -e MIGRATEX_ADMIN_TOKEN -e MIGRATEX_KEY \
  -v migratex-console:/opt/migratex/.migratex-web \
  migratex-web:local
```

Em Linux, use a rede do host somente em máquina local confiável para acessar a porta 8790 em loopback. O simples mapeamento de porta para uma interface de rede do container não funciona com esse bind. Para o volume de estado, assegure permissão de escrita ao usuário postgres do container antes de iniciar. Monte as configurações e diretórios adicionais necessários em /opt/migratex. Para upgrade físico, prefira a instalação nativa. Não monte o socket Docker no serviço.

## Limites desta versão

O armazenamento administrativo é SQLite local. PostgreSQL compartilhado, usuários individuais, permissões granulares, retenção configurável, implantação compartilhada e observabilidade de produção permanecem pendentes. As listas são paginadas ou limitadas na interface. Catálogos grandes e históricos de upgrade precisam de paginação no servidor. A transferência não oferece workers configuráveis, checkpoints, retomada ou estimativa de tempo. A comparação não é uma análise semântica completa de DDL.

## Validação da interface compartilhada

Com Chrome instalado e a porta 8790 livre, execute na raiz em PowerShell

```powershell
go build -o bin/server.exe ./cmd/migratex-server
go build -o bin/migrate.exe ./cmd/migrate
Set-Location web
npm.cmd ci
npm.cmd run lint
npm.cmd run build
npm.cmd test
```

Para incluir PostgreSQL descartável, inicie Docker e defina `$env:MIGRATEX_WEB_E2E="1"` antes de executar os testes. O roteiro usa um perfil temporário e a imagem `postgres:17-bookworm`. Confere a tabela e o histórico após migrations, testa a transferência entre schemas e verifica o bloqueio de atualização entre perfis do mesmo cluster. O fluxo de upgrade bem-sucedido tem testes próprios no Core.

Use `$env:MX_SHOTS="1"` para salvar capturas do ambiente de teste no diretório temporário. O [guia Desktop](desktop.md) descreve os atalhos, o comportamento do teste de conexão e o ensaio WebView2.
