# Estratégias

## logical

Um banco por plano. O destino já deve existir e estar vazio. Pode estar em outro servidor. O cliente do destino gera um arquivo custom com [pg_dump](https://www.postgresql.org/docs/18/app-pgdump.html). Após a conferência, [pg_restore](https://www.postgresql.org/docs/18/app-pgrestore.html) usa uma transação e para no primeiro erro. O módulo não usa --clean. Provisione roles e configurações globais separadamente. Use apenas origens confiáveis, pois o conteúdo restaurado pode executar código privilegiado.

## physical

O modo de cópia preserva os arquivos de origem. Após o backup, o serviço para o destino e a origem, roda [pg_upgrade](https://www.postgresql.org/docs/18/pgupgrade.html) com --check e só prossegue se a verificação passar. Inicia o destino e atualiza estatísticas com vacuumdb. Scripts SQL adicionais exigem revisão manual. Não há hard links nem exclusão automática do cluster antigo.

## Replicação lógica

Estratégia futura. [As restrições do PostgreSQL](https://www.postgresql.org/docs/18/logical-replication-restrictions.html) exigem planejamento separado para DDL, sequências e outros objetos. A troca de conexões e o tratamento de escritas posteriores continuam sob responsabilidade do operador.
