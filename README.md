# MigrateX

O MigrateX é uma ferramenta de linha de comando escrita em Go para gerenciar migrations versionadas de bancos de dados. Na Etapa 1, você pode inicializar projetos locais e criar pares de arquivos SQL. O pacote de descoberta valida e ordena esses arquivos. Nenhum comando se conecta ao banco de dados ou executa SQL.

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

logging:
  level: info
  format: text
```

- **Banco de dados** — O campo `database.driver` aceita `postgres`, `mysql`, `sqlserver` e `oracle`. Nesta etapa, o MigrateX apenas valida esses valores.
- **Conexão** — O campo `database.dsn` é obrigatório. Você pode manter `${DATABASE_URL}` no arquivo e criar migrations sem definir a variável. Ao carregar a configuração completa, o pacote Go substitui as referências pelos valores das variáveis de ambiente e rejeita variáveis ausentes ou vazias. Mantenha as credenciais fora do controle de versão.
- **Migrations** — Os campos `directory` e `table` são obrigatórios. O MigrateX interpreta caminhos relativos em `directory` a partir da pasta que contém o arquivo YAML.
- **Execução** — O campo `timeout` exige uma duração positiva no formato do Go, como `30s` ou `2m`. Por padrão, `transaction` vale `true` e `allow_dirty` vale `false`. Essas opções ficam reservadas para etapas futuras.
- **Logs** — Os níveis aceitos são `debug`, `info`, `warn` e `error`. Os formatos disponíveis são `text` e `json`. As mensagens de diagnóstico vão para `stderr`.

O MigrateX rejeita campos desconhecidos e arquivos com mais de um documento YAML.

## Nomes, versões e descoberta de arquivos

O comando `create` converte as letras para minúsculas e substitui espaços e hífens por sublinhados. Por exemplo, `"Add Users"` vira `add_users`. O nome normalizado deve começar com uma letra de `a` a `z` e conter apenas letras desse intervalo, dígitos e sublinhados simples entre palavras.

A versão usa a data e a hora em UTC no formato `YYYYMMDDHHMMSS` (ano, mês, dia, hora, minuto e segundo). Crie uma migration por vez em cada diretório. Se a versão já existir, tente novamente no segundo seguinte.

A descoberta examina apenas o diretório indicado. Ela rejeita subdiretórios, nomes inválidos, versões duplicadas e pares incompletos. A única exceção é o arquivo `.gitkeep`, que mantém a pasta vazia no Git. Corrija as inconsistências antes de criar outra migration.

Consulte a [documentação de arquitetura](docs/architecture.md) para entender as responsabilidades dos pacotes e o tratamento de falhas.

## Próximas etapas

O planejamento inclui adaptadores para bancos de dados, execução de migrations pendentes, histórico, reversão de alterações (rollback), validação de integridade por checksum e integração com pipelines de CI/CD. A previsão é começar por PostgreSQL, MySQL e SQL Server e adicionar Oracle posteriormente.
