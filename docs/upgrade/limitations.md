# Limites e testes

O módulo não gerencia todos os bancos de um servidor remoto, instalação de pacotes, criação de roles, tablespaces personalizados ou replicação lógica. Não automatiza cutover. Não há dump paralelo, hard links, importação de backups externos ou ensaio automático em um terceiro servidor.

O inventário cobre relações, colunas, rotinas, gatilhos, índices, restrições, extensões e parte das ACLs. Não prova equivalência de definições, permissões efetivas, configurações externas ou integridade referencial completa. Exija destino recém-provisionado. A análise de catálogo não detecta todo objeto possível.

As leituras completas e a ordenação no servidor podem ser caras. O cliente calcula hashes incrementalmente. Mudanças na representação textual de valores entre versões podem gerar divergências. O espaço estimado é uma aproximação. Não há medição do disco de um destino lógico remoto.

## Reproduzir os ensaios

Em ambiente com Docker Linux e imagens oficiais PostgreSQL disponíveis, execute na raiz em um shell POSIX.

```sh
CGO_ENABLED=0 GOOS=linux go build -o bin/mxlinux ./cmd/migrate
MIGRATEX_E2E_BIN="$PWD/bin/mxlinux" go test -count=1 -v ./internal/upgrade -run TestUpgrade
```

Os testes criam redes internas e clusters descartáveis. Exercitam 14 → 17, 17 → 18 e 9.3 → 18 no modo lógico e 17 → 18 no físico. Sem a variável, os ensaios Docker de upgrade são pulados. Esses casos pequenos não qualificam um ambiente de produção. Teste TLS, volumes, extensões, espaço, interrupções e recuperação no seu ambiente de homologação.
