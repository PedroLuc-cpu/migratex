# MigrateX

No Desktop Windows x64, o [PostgreSQL nativo](docs/upgrade/backup-studio.md) permite usar backups lógicos confiáveis sem Docker. Instale a série 18 em Configurações. Os passos com Docker descrevem o modo alternativo.

## MigrateX Desktop

No Windows x64, execute `bin/MigrateX-Setup-x64.exe` após gerar o pacote. O [guia do Desktop](docs/desktop.md) explica a instalação, a primeira conexão PostgreSQL e a recuperação do perfil local. O aplicativo abre em janela própria e dispensa o servidor Web.

O [PostgreSQL Backup Upgrade Studio](docs/upgrade/backup-studio.md) identifica dumps lógicos e cópias físicas offline. O Backup Analyzer gera inventários versionados no workspace sem executar o SQL do arquivo. Após a análise, prepare uma origem isolada e um destino vazio em Docker local. Use **Analisar compatibilidade** para confrontar o inventário com os dois ambientes e consultar o histórico de riscos. O relatório recomenda uma estratégia e permite salvar uma alternativa elegível. Em **Gerar plano e simular**, confira os pré-requisitos, o espaço disponível e os riscos. Depois da aprovação, **Executar atualização** exige uma confirmação separada e grava apenas no destino isolado. Com os dois ambientes ativos, use **Validar atualização** para comparar objetos e dados. Revise as ressalvas, salve o relatório JSON e use **Exportar banco atualizado** para gerar um novo dump Custom.

O [Database Migration Studio](docs/studio.md) do Desktop importa backups PostgreSQL, mantém o PostgreSQL restaurado no Docker local e oferece o Database Inspector para consultar estrutura e registros em modo de leitura. O perfil local guarda o inventário e a referência ao ambiente.

## MigrateX Web

O [guia do console local](docs/web.md) explica como compilar o frontend React, configurar os tokens e o cofre de conexões, executar `migratex-server` e usar a API. O console atende PostgreSQL e compartilha os motores de migrations e upgrades com a CLI.

## Atualização de versões do PostgreSQL

O [Database Upgrade Manager](docs/upgrade/overview.md) planeja e executa atualizações lógicas e físicas. Configure [upgrade.yaml](docs/upgrade/postgresql.md) e consulte os [comandos e o painel local](docs/upgrade/cli.md). Antes de executar, leia os [limites](docs/upgrade/limitations.md) e prepare a [recuperação](docs/upgrade/backup-recovery.md).

```sh
migrate upgrade inspect --source antigo
migrate upgrade plan --source antigo --target novo --strategy logical
```

## Migrations SQL

O MigrateX é uma ferramenta de linha de comando escrita em Go para gerenciar migrations versionadas de bancos de dados. A CLI cria pares de arquivos SQL locais e executa migrations no PostgreSQL com histórico, reversão e verificação de integridade.

## Compilação e instalação

Use o Go 1.27.5 ou superior. Na raiz do repositório, execute os comandos abaixo para compilar, testar, analisar e instalar a ferramenta.

```sh
go build -o bin/ ./cmd/migrate
go test ./...
go vet ./...
go install ./cmd/migrate
```

Para usar o comando `migrate` em qualquer diretório, adicione ao `PATH` o diretório de instalação dos executáveis do Go (`GOBIN` ou, por padrão, `GOPATH/bin`). Você também pode executar a compilação local em `bin/migrate` ou, no Windows, em `bin\migrate.exe`.

Se tiver o Make instalado, você pode usar `make build`, `make test` e `make vet`.

## Primeiros passos

No diretório da sua aplicação, consulte a versão, inicialize o projeto e crie a primeira migration.

```sh
migrate version
migrate init
migrate create create_users_table
migrate create --help
```

O comando `init` preserva os arquivos existentes e cria apenas o que falta. Após executar o exemplo, você terá uma estrutura como esta.

```text
.gitignore
migratex.yaml
migrations/
  20261217090000_create_users_table.up.sql
  20261217090000_create_users_table.down.sql
```

Cada arquivo começa com comentários que identificam o nome, a versão e a direção da migration. Escreva o SQL para aplicar a alteração no arquivo `.up.sql` e o SQL para desfazê-la no `.down.sql`.

A CLI exibe os caminhos criados na saída padrão (`stdout`) e retorna o código `0` em caso de sucesso. Em caso de falha, envia a mensagem para a saída de erro (`stderr`) e retorna o código `1`.

### Como usar outro diretório

Para manter o projeto em uma pasta separada, indique o diretório na inicialização e o arquivo de configuração na criação.

```sh
migrate init --path ./database
migrate create "Add Users" --config ./database/migratex.yaml
```

No comando `create`, a opção `--path` substitui o diretório de migrations configurado apenas para aquela execução. Informe um diretório existente com caminho absoluto ou relativo ao diretório de trabalho. Neste exemplo, a pasta `./other` já deve existir.

```sh
migrate create add_index --config ./database/migratex.yaml --path ./other
```

## Configuração

Por padrão, o MigrateX procura o arquivo `migratex.yaml` no diretório de trabalho. O comando `init` cria o arquivo com o conteúdo abaixo.

```yaml
database:
  driver: postgres
  dsn: ${DATABASE_URL}

migrations:
  directory: ./migrations
  table: migratex_schema_migrations

execution:
  transaction: true
  timeout: 30s
  allow_dirty: false

safety:
  require_confirmation: true
  block_destructive_operations: false
  allow_checksum_mismatch: false

logging:
  level: info
  format: text
```

- **Banco de dados** — O campo `database.driver` aceita `postgres`, `mysql`, `sqlserver` e `oracle`. Os comandos de banco exigem `postgres`. Os demais valores são aceitos somente na configuração local.
- **Conexão** — O campo `database.dsn` é obrigatório. Você pode manter `${DATABASE_URL}` no arquivo e criar migrations sem definir a variável. Ao carregar a configuração completa, o pacote Go substitui as referências pelos valores das variáveis de ambiente e rejeita variáveis ausentes ou vazias. Mantenha as credenciais fora do controle de versão.
- **Migrations** — Os campos `directory` e `table` são obrigatórios. O MigrateX interpreta caminhos relativos em `directory` a partir da pasta que contém o arquivo YAML.
- **Execução** — O campo `timeout` exige uma duração positiva no formato do Go, como `30s` ou `2m`. Por padrão, `transaction` vale `true` e `allow_dirty` vale `false`. `timeout` vale separadamente para conexão, espera pelo lock, planejamento, confirmação e cada migration. O carregador rejeita `allow_dirty: true` e `allow_checksum_mismatch: true`.
- **Logs** — Os níveis aceitos são `debug`, `info`, `warn` e `error`. Os formatos disponíveis são `text` e `json`. As mensagens de diagnóstico vão para `stderr`.

O MigrateX rejeita campos desconhecidos e arquivos com mais de um documento YAML.

## Nomes, versões e descoberta de arquivos

O comando `create` converte as letras para minúsculas e substitui espaços e hífens por sublinhados. Por exemplo, `"Add Users"` vira `add_users`. O nome normalizado deve começar com uma letra de `a` a `z` e conter apenas letras desse intervalo, dígitos e sublinhados simples entre palavras.

A versão usa a data e a hora em UTC no formato `YYYYMMDDHHMMSS` (ano, mês, dia, hora, minuto e segundo). Crie uma migration por vez em cada diretório. Se a versão já existir, tente novamente no segundo seguinte.

A descoberta examina apenas o diretório indicado. Ela rejeita subdiretórios, nomes inválidos, versões duplicadas e pares incompletos. A única exceção é o arquivo `.gitkeep`, que mantém a pasta vazia no Git. Corrija as inconsistências antes de criar outra migration.

Consulte a [documentação de arquitetura](docs/architecture.md) para entender as responsabilidades dos pacotes e o tratamento de falhas.

## PostgreSQL

Configure `DATABASE_URL` no ambiente do processo. Para desenvolvimento local, um exemplo de DSN é `postgres://usuario@localhost:5432/aplicacao?sslmode=disable`. Use TLS adequado ao ambiente e injete senhas pelo gerenciador de segredos. O usuário precisa de acesso ao banco, ao esquema, à tabela interna e aos objetos alterados pelos scripts.

Depois de editar os arquivos UP e DOWN, consulte o estado e aplique as migrations desejadas.

```sh
migrate status
migrate up --steps 3
migrate up
migrate history --limit 20
migrate status --config ./database/migratex.yaml
```

- `status` mostra a versão atual, os estados `APPLIED` e `PENDING` e as contagens. Inconsistências interrompem a consulta com erro.
- `up` aplica todas as pendentes por versão crescente. A primeira falha interrompe a sequência. As etapas já confirmadas permanecem aplicadas.
- `history` lista as aplicações vigentes e as tentativas incompletas, das mais recentes às mais antigas. Funciona mesmo se os arquivos tiverem sido removidos. Sem `--limit`, mostra todos os registros.

### Reversão

```sh
migrate down
migrate down --steps 3
migrate down --steps 3 --force
```

Por padrão, `down` reverte a maior versão aplicada. Com `--steps`, reverte até o limite indicado em ordem decrescente. Se houver mais de uma reversão, digite `sim` para confirmar. Em automações, `--force` dispensa apenas essa pergunta. Os limites explícitos devem ser positivos. Um DOWN bem-sucedido remove o registro e torna a versão pendente novamente.

### Histórico e checksums

Na primeira operação de banco, exceto `validate`, o MigrateX cria `migratex_schema_migrations` no esquema atual. Para personalizar, defina `migrations.table` com até 63 caracteres ASCII, começando por letra ou sublinhado e usando apenas letras, dígitos e sublinhados. Reserve a tabela para a ferramenta.

| Coluna | Tipo | Conteúdo |
| --- | --- | --- |
| `version` | VARCHAR(14) | Chave primária |
| `name` | VARCHAR(255) | Nome da migration |
| `checksum` | VARCHAR(64) | SHA-256 hexadecimal do UP |
| `checksum_down` | VARCHAR(64) | SHA-256 hexadecimal do DOWN |
| `applied_at` | TIMESTAMPTZ | Data de aplicação, padrão NOW() |
| `execution_time_ms` | BIGINT | Duração do SQL em milissegundos |
| `success` | BOOLEAN | Sucesso, padrão TRUE |
| `execution_status` | TEXT | Estado `applied` ou `dirty` |
| `execution_type` | TEXT | Origem `migration`, `baseline` ou `repair` |
| `direction` | TEXT | UP ou DOWN enquanto a operação está incompleta |
| `started_at` | TIMESTAMPTZ | Início da tentativa |
| `error_message` | TEXT | Diagnóstico sanitizado, quando disponível |

Todos os campos são obrigatórios. O histórico conserva tentativas incompletas. Mudanças de espaços ou quebras de linha alteram o checksum. Em caso de divergência, recupere os arquivos originais do controle de versão e crie uma nova migration para fazer ajustes.

### Transações e concorrência

Por padrão, cada script e a alteração correspondente no histórico usam uma única transação. Não inclua `BEGIN`, `COMMIT` ou `ROLLBACK` nos scripts. Para comandos incompatíveis com transações, como `CREATE INDEX CONCURRENTLY`, use uma migration de um único comando e uma configuração com `execution.transaction: false`. Nesse modo, SQL e histórico podem divergir em caso de falha. Inspecione o esquema antes de repetir.

O PostgreSQL recebe cada script inteiro, inclusive blocos PL/pgSQL. Um advisory lock de sessão serializa operações no mesmo banco, esquema e tabela. Use conexão direta ou um proxy com afinidade de sessão. Consulte as [decisões de arquitetura do motor](docs/architecture/motor.md).

## Segurança e recuperação

O executável do repositório continua sendo `migrate`. Para usar o nome `migratex`, compile com `go build -o bin/migratex ./cmd/migrate` ou use `bin/migratex.exe` no Windows. Faça um backup e teste a restauração antes de mudanças críticas. Use uma conta com as permissões mínimas necessárias.

### Adotar um banco existente

Use baseline apenas depois de conferir quais migrations já estão refletidas no banco. Escolha **um** dos exemplos.

```sh
migrate baseline --version 20261217090000
migrate baseline
migrate baseline --version 20261217090000 --force
```

O limite deve corresponder a um par existente. Sem limite, todas as versões locais entram no histórico. O comando exige histórico vazio e grava os hashes de UP e DOWN em um lote, sem executar os scripts. **Baseline não compara o schema físico com os arquivos.** Uma escolha incorreta pode pular alterações necessárias ou permitir que um DOWN remova estruturas preexistentes.

### Verificar a integridade

```sh
migrate validate
migrate validate --strict
migrate history --limit 20
```

`validate` usa uma sessão somente leitura. Se a tabela estiver ausente, retorna erro sem criá-la. Verifica estrutura, ordem, pares, versões, estados e os dois hashes. O modo `--strict` também falha quando há migrations pendentes. Uma migration aplicada após uma lacuna bloqueia a execução. Em caso de arquivos alterados, compare os hashes exibidos e recupere os bytes originais, inclusive as quebras de linha.

### Investigar e resolver dirty

1. Interrompa as automações. Consulte `history` e `validate` e identifique a versão, a direção e o diagnóstico. `applied` indica uma aplicação registrada. `dirty` indica que a conclusão não foi confirmada.
2. Inspecione o schema e os dados reais com o responsável pelo banco. Confira o backup e os arquivos originais. Uma transação revertida preserva o estado anterior. Sem transação, o SQL pode ter produzido todos, alguns ou nenhum dos efeitos esperados.
3. Conclua ou reverta manualmente as mudanças com um plano revisado. Escolha **somente um** dos comandos conforme o estado verificado.

```sh
migrate repair --version 20261217090000 --mark-applied
migrate repair --version 20261217090000 --mark-rolled-back
```

4. Execute `migrate validate` e `migrate status` antes de retomar as migrations.

`repair` altera apenas o histórico e a auditoria. Marcar como aplicada sem conferir o banco pode ocultar SQL ausente. Marcar como revertida remove o registro e permite reaplicar o UP. O comando não executa SQL dos arquivos, não substitui hashes divergentes e não tenta reverter automaticamente uma falha. Se houver uma única versão dirty, é possível omitir `--version`. Sem modo, o comando orienta a escolha e não corrige registros. Repetir a mesma decisão com versão explícita não gera uma nova alteração.

### Confirmações e bloqueios

- `safety.require_confirmation: true` pede confirmação para todo lote UP/DOWN não vazio, inclusive em configurações antigas sem a seção `safety`. Com `false`, riscos, reversões múltiplas e mudanças por baseline ou repair ainda exigem confirmação.
- `safety.block_destructive_operations: true` rejeita o lote inteiro se houver operações destrutivas ou de efeito incerto. O padrão é `false`, com aviso e confirmação. A triagem considera comentários, literais, identificadores e blocos delimitados. SQL dinâmico, funções e triggers podem ter efeitos indiretos que ela não detecta.
- Digite `sim` para confirmar. Em automações previamente revisadas, use por exemplo `migrate up --steps 1 --force`. A opção dispensa apenas a pergunta. Nenhum parâmetro permite ignorar o bloqueio configurado, um checksum divergente ou executar migrations com estado dirty.

Consulte a [arquitetura de recuperação](docs/architecture/motor.md#integridade-e-recuperação) antes de atualizar bancos existentes.

## Testes de integração

Com Docker ativo e acessível, execute `go test -count=1 -v ./internal/database/postgres -run TestIntegracao`. O Testcontainers cria um PostgreSQL 16 descartável, sem usar a sua `DATABASE_URL`. Se o Docker estiver indisponível, o teste aparece como `SKIP`. Confira se o resultado individual foi `PASS` antes de considerar a integração validada.
