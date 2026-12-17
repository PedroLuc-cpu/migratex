# Diagnóstico

| Sintoma | Como proceder |
|---|---|
| Conexão recusada | Verifique a variável de ambiente, URL, porta, CA, privilégios e pg_hba.conf sem imprimir a senha. |
| Ferramenta ausente | Use diretório absoluto e confiável da versão correspondente. Confira permissões e ausência de links. |
| Plano alterado | Suspenda escritas e compare os perfis, binários, extensões e conteúdo. Gere um plano novo. |
| Espaço insuficiente | Reserve capacidade para backup, WAL, cópia e ordenação temporária. Confira também o volume remoto. |
| Restauração falhou | Leia o código de saída e os logs privados do PostgreSQL. Confira roles e restrições. Isole o destino. |
| Divergência de dados | Compare os resumos por tabela, tipos, sequências e large objects. Adie a troca da aplicação. |
| Lock após interrupção | Localize o ID gravado no lock, confirme que não há processos ativos e preserve o relatório. Libere manualmente apenas reservas comprovadamente órfãs. |

Não reutilize um plano consumido. Para falhas após a parada de serviços, siga o [procedimento de recuperação](backup-recovery.md).
