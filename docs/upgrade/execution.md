# Execução e auditoria

1. Faça um ensaio, reserve espaço nos dois servidores e suspenda escritas, inclusive jobs e uso de sequências. Gere o plano definitivo com os dados estáveis.
2. Revise versões, indisponibilidade, riscos, verificações, backup e recuperação. Execute check. Se algo mudar, replaneje.
3. Confirme o ID. A reserva torna o plano de uso único. A operação registra Pending e Preparing, adquire os locks e repete a análise.
4. Em Running, a estratégia gera e verifica o backup, confere os inventários novamente e executa as ferramentas. Em Validating, o serviço compara o destino com o snapshot do plano.
5. Confira Completed ou CompletedWithWarnings, revise as ressalvas e teste a aplicação antes de trocar as conexões manualmente.

O relatório registra etapas, duração, comandos, argumentos não secretos, códigos e volumes de stdout e stderr. O texto bruto dos processos fica fora do relatório. A autenticação das ferramentas usa [PGPASSFILE](https://www.postgresql.org/docs/18/libpq-pgpass.html) temporário quando há senha.

Falhas antes de impacto resultam em Failed. Um cancelamento pode passar por CancelRequested e Cancelled. Depois de iniciado um passo de impacto, falhas ou cancelamentos exigem RecoveryRequired. Um encerramento abrupto pode deixar o último estado e os locks em disco. Confirme a situação real antes de intervir. Não há retomada automática ou pausa.
