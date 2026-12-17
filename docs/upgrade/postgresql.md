# Configuração do PostgreSQL

Crie um arquivo privado `upgrade.yaml` separado de migratex.yaml.

```yaml
state_dir: .migratex-upgrade
timeout: 2h
servers:
  antigo:
    dsn_env: MX_ORIGEM
    bin_dir: /usr/lib/postgresql/17/bin
    data_dir: /srv/pg17
  novo:
    dsn_env: MX_DESTINO
    bin_dir: /usr/lib/postgresql/18/bin
    data_dir: /srv/pg18
# checks:
#   pedidos: SELECT count(*) > 0 FROM public.pedidos
```

Forneça as variáveis por um gerenciador de segredos. Use URLs como `postgresql://operador@db.exemplo:5432/postgres?sslmode=verify-full`, com a senha codificada quando exigida. Configure a CA no cliente. Apenas em laboratório isolado, `allow_local_plaintext: true` no perfil permite `sslmode=disable`. Essa opção não confere se a rede é privada.

Use perfis de administrador PostgreSQL e consultas confiáveis. Cada check deve ser um SELECT booleano sem ponto e vírgula, com nomes qualificados. Ele precisa retornar verdadeiro na origem e no destino restaurado. O timeout padrão é uma hora. O estado é relativo ao YAML, com modo 0700 em Unix. Restrinja as ACLs no Windows, inclusive as do diretório temporário.

O modo lógico precisa de pg_dump e pg_restore em bin_dir do destino. O físico precisa dos dois diretórios de dados e binários, Linux local, proprietário sem root, IP de loopback, portas distintas e mesmo usuário. Use caminhos absolutos simples sem links. Inicialize o destino com locale, encoding, tamanho de bloco e checksums compatíveis. Garanta autenticação local para pg_upgrade, acesso de replicação para pg_basebackup e espaço para a cópia. Desative reinícios automáticos e desconecte clientes antes de confirmar.
