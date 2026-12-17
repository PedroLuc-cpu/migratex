# Motor de migrations PostgreSQL

## Responsabilidades

A CLI carrega a configuração completa, valida as opções e apresenta resultados. O adaptador `internal/database/postgres` abre uma conexão nativa `pgx/v5` por comando. O motor em `internal/migration` recebe uma interface de sessão com três operações, `Historico`, `Executar` e `Ajustar`. Ele desconhece o driver e o Cobra.

## Sessão e concorrência

1. A conexão consulta `current_schema()` para validar o acesso e fixar o esquema.
2. O adaptador valida o nome da tabela, qualifica o identificador com `pgx.Identifier` e obtém uma chave de 64 bits com `hashtextextended`. O PostgreSQL já separa advisory locks por banco.
3. A sessão adquire `pg_advisory_lock` antes de criar a tabela. Assim, duas primeiras execuções também ficam serializadas.
4. A sessão mantém o lock durante a leitura do histórico, a validação, a confirmação e todas as etapas. Até `status` e `history` aguardam para evitar leituras intermediárias.
5. A liberação explícita e o fechamento usam contextos de limpeza independentes do prazo da operação. O encerramento da sessão também libera seus locks.

Use conexão direta ou um proxy com afinidade de sessão. Um pool externo por transação pode trocar a sessão entre chamadas. O lock coordena apenas participantes que usam a mesma chave. Não bloqueia alterações externas ao MigrateX.

## Planejamento e integridade

A descoberta fornece pares ordenados por versão. O motor lê os dois arquivos de cada par em memória, calcula SHA-256 sobre os bytes originais e compara nome e hashes com os registros aplicados. A coluna adicional `checksum_down` preserva a integridade do script de reversão sem alterar o hash do UP. Arquivos ausentes, versões duplicadas, registros sem sucesso e divergências interrompem o planejamento antes do primeiro script, mesmo com `--steps` ou `--force`.

O motor filtra pendentes em ordem crescente ou aplicadas em ordem decrescente e então aplica o limite. Ele executa o conteúdo já validado. O consumo de memória cresce com o tamanho total dos arquivos. O histórico mostra apenas o estado persistido e pode ser consultado sem arquivos locais.

## Execução e falhas

Cada etapa transacional usa a mesma transação para executar SQL e inserir ou remover um registro. Em caso de erro, o adaptador tenta desfazer a etapa e preserva erros de limpeza. Uma falha na confirmação pode deixar o resultado incerto se a conexão cair. Consulte o histórico antes de repetir.

O driver envia o SQL sem parâmetros pelo protocolo simples. Uma mensagem com vários comandos pode formar uma transação implícita do PostgreSQL mesmo sem transação explícita. As consultas internas usam parâmetros para valores. A duração persistida mede o SQL em milissegundos, enquanto o progresso da CLI inclui a atualização do histórico e a confirmação.

Execute apenas scripts revisados. A proteção contra referências diretas ao nome reservado também pode rejeitar comentários ou literais. Ela não isola SQL dinâmico ou funções com efeitos indiretos. Não altere a tabela interna, o estado da sessão, os locks nem os limites de transação. Sem uma transação explícita, uma falha entre SQL e histórico exige inspeção manual.


## Integridade e recuperação

### Evolução do histórico

O adaptador inspeciona as colunas, tipos, obrigatoriedade e chave primária no catálogo do PostgreSQL depois de obter o lock. Ele reconhece a estrutura de sete colunas da Etapa 2, inclusive `checksum_down`. Um formato parcial ou incompatível provoca erro. Faça backup e conceda ao operador responsável permissão para alterar a tabela na primeira atualização.

A evolução adiciona `execution_type`, `execution_status`, `direction`, `started_at` e `error_message`. Os registros anteriores recebem origem `migration`, estado `applied` e início igual a `applied_at`. O lote DDL e a atualização dos horários usam uma única mensagem em transação implícita. Não há descarte de registros nem recálculo de hashes. Um registro antigo com `success=false` é inconsistente e requer investigação.

`validate` ativa `default_transaction_read_only` na sessão dedicada e usa uma projeção compatível para a estrutura antiga. Não inicializa nem atualiza tabelas. Os demais comandos de banco podem inicializar ou evoluir a estrutura. As versões aplicadas devem formar um prefixo dos arquivos ordenados e suas datas de aplicação não podem retroceder. O modo estrito também exige ausência de pendências.

### Transições

| Operação | Antes do SQL | Sucesso | Falha sem atomicidade |
| --- | --- | --- | --- |
| UP | Insere dirty, direção UP | Converte em applied | Mantém dirty |
| DOWN | Atualiza applied para dirty, direção DOWN | Remove o registro | Mantém dirty |

Com transações, início, SQL e conclusão ficam na mesma transação. O rollback confirmado desfaz também o marcador. Em caso de perda da resposta ao commit, consulte o histórico antes de decidir se deve repetir. Sem transações, o marcador é confirmado antes do script. Se a sessão cair, pode faltar o diagnóstico, mas o marcador permanece até a conclusão ou o ajuste manual. `applied_at` em um UP dirty é provisório. Em um DOWN dirty conserva a aplicação anterior. O diagnóstico usa mensagens controladas do adaptador, sem armazenar o script, a DSN ou o erro bruto do servidor.

### Ajustes manuais

Baseline e repair utilizam a mesma exclusão mútua da execução. As alterações e os eventos de auditoria são confirmados na mesma transação, mesmo se `execution.transaction` estiver desabilitado. No esquema da tabela de histórico, o nome da auditoria é `migratex_audit_` seguido dos primeiros 32 dígitos hexadecimais do SHA-256 do nome configurado da tabela. Cada evento contém data, papel do banco, versão, nome, ação, estados anterior e posterior e os dois hashes. O registro sobrevive à remoção da versão. Proteja as permissões dessas tabelas.

Baseline exige histórico vazio. Repair pode registrar a próxima versão pendente após aplicação manual ou remover a última registrada após reversão manual. Quando há dirty, corrija primeiro as versões incompletas. Confirme aplicações da mais antiga para a mais nova e reversões na ordem inversa. Uma versão inexistente, uma lacuna ou um checksum divergente impede o ajuste.

### Análise estática

O motor faz uma triagem léxica de todo o lote selecionado antes de iniciar o primeiro script. Considera comentários aninhados, aspas e delimitadores dollar-quoted. Detecta DROP, TRUNCATE, DELETE, UPDATE e MERGE. Comandos não classificados e blocos procedurais exigem revisão. O motor rejeita controle explícito de transações e chamadas diretas de liberação de advisory locks. A triagem não substitui o parser do servidor, não inspeciona triggers ou funções chamadas e pode produzir falsos positivos. A confirmação é limitada por tempo e um cancelamento não dispara DOWN.
