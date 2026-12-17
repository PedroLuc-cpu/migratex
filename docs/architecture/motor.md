# Motor de migrations PostgreSQL

## Responsabilidades

A CLI carrega a configuração completa, valida as opções e apresenta resultados. O adaptador `internal/database/postgres` abre uma conexão nativa `pgx/v5` por comando. O motor em `internal/migration` recebe uma interface de sessão com duas operações, `Historico` e `Executar`. Ele desconhece o driver e o Cobra.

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
