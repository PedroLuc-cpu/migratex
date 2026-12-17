# Database Upgrade Manager

O comando `migrate upgrade` atualiza uma instalação PostgreSQL a partir de dois perfis administrados pelo operador. O Migration Engine continua responsável pelos pares de arquivos SQL e por seu próprio histórico.

Comece pelos [requisitos](postgresql.md), compare as [estratégias](strategies.md) e faça um ensaio com dados descartáveis seguindo a [CLI](cli.md). Confira [compatibilidade](compatibility.md), [execução](execution.md) e [recuperação](backup-recovery.md) antes da janela de manutenção.

A atualização depende das versões, extensões, permissões, dados e ambiente. A aprovação do plano não substitui o ensaio da aplicação. Consulte também a [arquitetura](architecture.md), as [limitações](limitations.md) e o [diagnóstico](troubleshooting.md).
