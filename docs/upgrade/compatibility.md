# Compatibilidade

O serviço lê server_version_num, identifica a plataforma e compara os dois inventários. Aceita como candidatos lógicos origens a partir de 9.2 e destinos 17 ou 18 de versão principal superior. Consulte os manuais de [pg_dump 17](https://www.postgresql.org/docs/17/app-pgdump.html) e [18](https://www.postgresql.org/docs/18/app-pgdump.html). O suporte de leitura do utilitário não certifica cada par de versões.

O modo físico restringe a origem a 14 ou superior e ambos os clusters ao banco postgres, sem slots nem transações preparadas. Confira os requisitos de [pg_upgrade 17](https://www.postgresql.org/docs/17/pgupgrade.html) e [18](https://www.postgresql.org/docs/18/pgupgrade.html).

| Resultado | Ação |
|---|---|
| Compatible | Critério atendido |
| Warning | Leia os riscos antes de confirmar |
| Incompatible | Corrija a incompatibilidade e gere outro plano |
| ManualInterventionRequired | Resolva o requisito indicado antes de replanejar |
| NotChecked | Obtenha acesso ou evidência suficiente para repetir a análise |

Versões de extensões indisponíveis, tablespaces personalizados, bibliotecas nativas ou destino ocupado impedem o avanço. Revise também mudanças de comportamento nas notas de cada versão, suporte do fornecedor e versões de collations do sistema. Antes do PostgreSQL 10, a identidade de origem depende do host e porta. Evite proxies e aliases alternativos.
