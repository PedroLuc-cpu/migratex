# PostgreSQL Backup Upgrade Studio

## Windows x64 · PostgreSQL nativo

Em Configurações ou no Studio, selecione o modo Windows e clique em **Instalar PostgreSQL 18**. O Desktop procura o ZIP ao lado do executável e, na ausência dele, baixa o pacote da EDB. Também aceita **Importar ZIP da EDB**. Instale a série da origem antes de criar o ambiente. Para SQL, mantenha a série 18 instalada mesmo ao usar outro servidor, pois o cliente psql 18 lê o script em modo restrito. Para reexportação lógica, o pg_dump é o da origem e o pg_restore é o do destino.

O catálogo fixa os pacotes x64 9.3.25-1, 17.12-4, 18.7-4 e 19.0-4 e verifica o SHA-256 antes da extração. A série 9.3 é obsoleta e precisa das DLLs do Visual C++ 2010 SP1 x64. O aplicativo extrai as DLLs do pacote verificado da Microsoft. Para uso offline coloque vcredist_x64.exe ao lado do ZIP do 9.3. A inclusão do 18 no instalador NSIS é opcional com /DPG18=caminho-absoluto-do-zip. O executável portátil sozinho não inclui os binários.

Use exclusivamente dumps lógicos confiáveis de um banco. O processo local tem limites de memória e processos, mas compartilha o perfil do Windows. O modo restrito do psql limita metacomandos e pode rejeitar scripts antigos. Revise papéis, extensões e permissões. A reexportação ignora proprietários e ACLs, preserva o schema public já existente e o comentário da extensão de sistema plpgsql. Não há conversão de clusters entre modos. Para PGDATA e upgrade físico selecione Docker e observe as restrições das etapas abaixo. As orientações sobre imagens, volumes e caminhos Linux aplicam-se ao modo Docker.

Cada ambiente possui dados privados em %LOCALAPPDATA%\MigrateX\PostgreSQL\ambientes, porta local em 127.0.0.1 e credenciais cifradas pelo cofre do aplicativo. Dados e arquivos restaurados em disco precisam da proteção do perfil Windows. O aplicativo não registra um serviço. Ao sair, solicita parada dos servidores gerenciados. Para reutilizá-los, inicie os ambientes retidos. Remova-os pela interface após conferir o resultado exportado. O PostgreSQL de outras instalações não é gerenciado.

Teste opcional em diretórios descartáveis com MIGRATEX_ZIPS apontando para a pasta com mxpg-9.3.25-1.zip, mxpg-17.12-4.zip, mxpg-18.7-4.zip e mxpg-19.0-4.zip e execute `go test -count=1 -run TestRuntimeWindows ./internal/studio`.

## Preparação de tabelas WITH OIDS

Refaça **Analisar compatibilidade** para gerar um relatório novo. Relatórios antigos não contêm o conjunto completo de tabelas. A primeira linha do diagnóstico mostra uma amostra. Abra **Revisar tabelas e SQL proposto** para filtrar a lista completa. O filtro é visual e não seleciona tabelas para a execução. Se o perfil exceder 4 MiB, a análise falha sem aprovar uma lista truncada.

Para um dump lógico de um banco PostgreSQL 9.3 a 11, o Studio oferece **Preparação sem OIDs e reexportação lógica** quando o único impedimento é WITH OIDS e as ferramentas estão disponíveis. A restauração direta permanece bloqueada. Dependências formais da coluna de sistema, herança, objetos especiais e membros de extensões impedem a remoção. O painel separa referências textuais a oid de dependências confirmadas. Revise manualmente rotinas, SQL dinâmico, clientes e integrações. As informações sobre bibliotecas C vêm de pg_depend. As rotas informadas pelo catálogo do destino não garantem compatibilidade binária. Nenhuma extensão é atualizada automaticamente.

1. Se algum cliente depende dos valores antigos, interrompa o fluxo. Confirme a presença dos OIDs no backup e planeje manualmente a preservação em uma coluna explícita e a adaptação das referências. O pg_dump antigo podia omitir os OIDs. Identificadores recriados na restauração podem ser diferentes.
2. Se a remoção for aceitável, confira a origem, o destino e o SQL. Digite `PREPARAR <id do relatório>` e clique em **Ensaiar correção e gerar plano**. Use exclusivamente backups confiáveis. A preparação executa o dump em cópias temporárias e demanda espaço para dois bancos adicionais. O worker tem limite de duas horas. O reconhecimento de COPY WITH OIDS é um indício textual, limitado aos primeiros 8192 bytes por linha. Não comprova preservação dos valores.
3. A cópia da origem é conferida por SHA-256 e restaurada com a mesma série. O Studio compara as tabelas com o relatório, aplica `ALTER TABLE ONLY … SET WITHOUT OIDS` em transação sem CASCADE e consulta novamente o catálogo. Reexporta em Custom, restaura em outro destino descartável e verifica os índices e restrições. Uma falha interrompe o processo. Consulte os eventos e o número da entrada TOC quando disponível. Não há tentativa de corrigir erros em cascata.
4. Revise a simulação e as ressalvas antes de aprovar e executar. O plano cifrado registra as tabelas e o ensaio. A aprovação e a execução revalidam as evidências e reutilizam o resultado desse ensaio. A execução prepara uma nova cópia a partir do backup verificado. O destino reservado pode precisar de recriação após falha. O arquivo e a origem retida são preservados.
5. Execute a validação de dados e objetos. A comparação dos registros não inclui o OID de sistema descartado. Revise extensões, permissões e comportamentos das aplicações antes de liberar o banco.

Teste opcional no Windows com os pacotes em MIGRATEX_ZIPS e `go test -timeout 20m -count=1 ./internal/studio -run TestPreparacaoOidsWindows`. O teste gera um dump Custom real com 23 tabelas, restaura, simula, executa, compara e verifica se a origem continua com os OIDs.

## Etapa 1 · Importação e detecção

No Desktop, abra **Backup Upgrade**. Selecione o arquivo ou diretório ou arraste uma única entrada para o painel. Para verificar Custom, Tar lógico e Directory, inicie o Docker local e disponibilize a imagem com `docker pull postgres:18-bookworm`. Use uma cópia offline, de procedência conhecida. A triagem de scripts SQL e cópias físicas é local e dispensa Docker. Nenhuma instrução SQL do backup é executada na importação.

Consulte nome, data, tamanho, categoria, formato, quantidade de arquivos, SHA-256 e evidência da versão. A versão do servidor de origem pode diferir da versão do programa que criou o dump. Um SQL produzido pelo PostgreSQL 9.3 pode omitir ambas. A interface mantém a origem desconhecida nesse caso.

| Entrada | O que é verificado | Limite |
| --- | --- | --- |
| SQL do pg_dump | Cabeçalho e marcador de término | Não comprova sintaxe, completude ou compatibilidade |
| SQL de cluster do pg_dumpall | Identificação do cluster e término | Pode incluir segredos e vários bancos. Exige revisão |
| Custom, Tar e Directory | Assinatura, catálogo e leitura pelo pg_restore 18 no contêiner sem rede | Não prova que a restauração funcionará |
| Diretório físico offline ou tar físico sem compressão | PG_VERSION, global/pg_control e arquivos em base na raiz do conjunto | Não comprova continuidade do WAL, consistência, arquitetura ou possibilidade de iniciar o cluster |

O diagnóstico físico sinaliza ausência de segmentos locais em pg_wal ou pg_xlog. É possível que o WAL esteja em arquivos separados. O importador rejeita postmaster.pid, links e arquivos especiais. Não copie um servidor em execução manualmente. Use uma ferramenta apropriada para gerar uma cópia consistente. Arquivos físicos compactados, conjuntos incrementais e tablespaces externos não têm suporte de recuperação.

## Persistência e segurança

O painel usa os mesmos workspaces do [Migration Studio](../studio.md). O SQLite mantém a referência cifrada em `fontes_studio` e os novos campos no resultado JSON em `operacoes`. A identificação da operação vincula a origem ao histórico. Não houve mudança no esquema. Reimporte um backup antigo para obter os novos campos. A cópia administrativa não contém o arquivo de origem.

O SHA-256 representa os bytes lidos ou o manifesto de caminhos, tamanhos e conteúdo de um diretório. Preserve o original e confirme sua procedência por um canal confiável. A assinatura calculada localmente não autentica o remetente. A leitura é em fluxo, com metadados proporcionais ao número de entradas. A inspeção de tar percorre os cabeçalhos sem extrair os membros no host.

**Workspace salvo** significa que a triagem terminou. A importação não cria ambientes. A preparação é uma ação separada e confirmada após a análise. O fluxo separado do Migration Studio continua aceitando restauração lógica individual no PostgreSQL 18 sob confirmação. O gerenciador de upgrades de servidores existentes mantém o fluxo próprio.

## Etapa 2 · Backup Analyzer

Selecione uma importação concluída e clique em **Analisar Backup**. O aplicativo confere a assinatura da origem antes de publicar o inventário. Se o arquivo mudou, faça uma nova importação. Cada execução recebe um ID independente. Use **Histórico de análises** para alternar entre versões. O inventário já salvo continua acessível sem a mídia original.

A árvore agrupa os rótulos encontrados por banco, schema e tipo. O grupo global ou sem banco informado também inclui dumps individuais sem nome de banco. Use os filtros, abra uma entrada na grade e siga as dependências identificadas. **Confirmado** indica um atributo diretamente reconhecido, **Parcial** indica uma extração incompleta. A contagem de entradas inclui comandos auxiliares, alterações, colunas e itens da TOC. Ela não equivale ao número de objetos distintos do banco nem ao número de registros. O total sem suporte conta construções omitidas. Zero bancos identificados significa que nenhum nome foi confirmado.

| Método | Evidência | Limitações |
| --- | --- | --- |
| SQL incremental | Declarações de bancos, schemas, tabelas, colunas, tipos, restrições, índices, views, rotinas, triggers, sequências, extensões e privilégios | Subconjunto de DDL. Não resolve todo o search_path, sobrecargas, SQL dinâmico, funções referenciadas em expressões ou todas as variantes de ALTER |
| Script de cluster | Roles, alterações de roles, tablespaces, concessões, configurações e blocos de conexão simples | Conexões complexas não recebem banco presumido. Senhas e valores de configurações são omitidos |
| Custom, Tar lógico e Directory | pg_restore 18 com --list --verbose, em cópia descartável isolada. IDs, tipo, schema, rótulo, proprietário e vínculos disponíveis | Não extrai DDL completo. Rótulos com espaços podem ser ambíguos. A versão da ferramenta usada fica registrada |
| PGDATA e Tar físico | Versão e presença de arquivos nos grupos base, global, WAL, tablespaces, mapa, manifesto e rótulo | Sem acesso ao catálogo lógico. Pastas vazias não participam do manifesto de arquivos |
| PGDATA 18 | pg_controldata e, com manifesto, pg_verifybackup sobre cópia sem rede, sem portas e sem iniciar o servidor | Requer Docker local e postgres:18-bookworm. Para outras versões ou tar físico a verificação é estrutural. Falha de verificação ou ferramenta indisponível aparece nos avisos |

O leitor SQL trata comentários aninhados, identificadores entre aspas, literais e blocos dollar-quoted. Ignora os registros de COPY FROM stdin. Os fragmentos exibidos são normalizados, com literais e corpos omitidos. Não os utilize como scripts de restauração. O leitor considera UTF-8 e reconhece a declaração convencional de LATIN1 no início do dump. Identificadores com codificação inválida geram avisos. As dependências são listas de IDs internos. Uma referência TOC sem destino mantém o número externo. Ausência de vínculo não implica independência.

### Segurança e limites

O Desktop chama os bindings AnalisarBackup e InventarioBackup. O worker existente publica eventos Wails e aceita cancelamento. O SQLite registra a execução em operacoes e o inventário cifrado em analises_studio, vinculado ao workspace. Não armazena blocos de dados do COPY. Trate nomes e definições como metadados confidenciais. Uma operação interrompida deve ser iniciada novamente.

O limite inicial é de 20.000 entradas, ajustável na tela até 50.000. O contrato Go também aceita limites de arquivos, bytes e segundos. Os padrões são 100.000 arquivos, 256 GiB e 1.800 segundos. O inventário é recortado em cerca de 12 MiB de metadados, com limite final de 32 MiB de JSON. A listagem da TOC é limitada a 16 MiB. O parser interrompe a análise em comandos acima de 65.536 tokens ou 1 MiB de tokens. Arquivos grandes são lidos em fluxo. A memória depende do número de arquivos e das entradas até os limites. Para conjuntos grandes, reserve espaço adicional no Docker.

## Verificação

Com Docker local, as imagens postgres:9.3, postgres:17-bookworm e postgres:18-bookworm disponíveis e PowerShell na raiz, execute

```powershell
$env:MIGRATEX_STUDIO_E2E = "1"
go test -count=1 -v ./internal/studio
```

O teste TestPostgresLegado gera quatro formatos e um script de cluster usando PostgreSQL 9.3 e uma cópia física de PostgreSQL 18. Os testes de tar também cobrem caminhos inseguros e entradas duplicadas. O ensaio WebView2 do Desktop verifica a reabertura do workspace.

## Etapa 3 · Ambientes PostgreSQL

1. Inicie o Docker local em modo Linux. Abra **Backup Upgrade**, selecione o workspace e conclua **Analisar Backup**.
2. Em **Ambientes PostgreSQL**, revise a origem. Um cabeçalho conhecido fixa a série. Para SQL sem versão, como alguns dumps 9.3, escolha manualmente a série correta. Essa escolha não altera o diagnóstico original.
3. Se faltar a imagem, confirme **Baixar PostgreSQL**. O download usa docker.io/library/postgres e não inicia servidores. A disponibilidade depende do registro e da arquitetura. Atualize as imagens locais depois de um pull externo.
4. Confira a procedência antes de confirmar **Restaurar origem**. Dumps e clusters podem executar código. O isolamento reduz a exposição, mas não torna seguro um backup desconhecido.
5. Selecione uma série a partir da 17 e confirme **Criar destino vazio**. As ações são independentes. Nenhum dado da origem é transferido, nenhuma compatibilidade é declarada e pg_upgrade não é chamado.
6. Use **Verificar**, **Parar** e **Iniciar** para administrar cada ambiente após reabrir o aplicativo. **Remover ambiente** exige seu ID e descarta o contêiner e o volume anônimo. A remoção é irreversível. O arquivo original e o histórico ficam preservados.

### Versões e isolamento

O catálogo offline oferece downloads de 9.3 a 9.6 e de 10 a 19. As datas seguem a [política de suporte do PostgreSQL](https://www.postgresql.org/support/versioning/) e precisam de atualização periódica. O catálogo também detecta séries numéricas locais posteriores com suporte não verificado. Aceita tags numéricas, bookworm e trixie do repositório postgres. Alpine, latest e tags de pré-lançamento ficam fora da seleção. O gerenciador verifica o digest do repositório e fixa o ID local na criação. Isso não substitui confiar no Docker local. A preparação confere as versões dos binários e do servidor e registra a versão exata no histórico.

Cada contêiner roda como postgres, sem porta publicada, rede externa, montagem do host ou privilégios adicionais. A raiz é somente leitura. O volume de dados usa /var/lib/postgresql/data até a série 17 e /var/lib/postgresql nas posteriores. Os limites são 2 GiB de memória, duas CPUs, 128 processos e duas horas por operação assíncrona. A verificação de espaço é preliminar. Reserve espaço adicional para dados descomprimidos, WAL e índices.

### Cobertura da origem

- SQL individual usa psql com interrupção no primeiro erro. Custom, Tar lógico e Directory usam pg_restore sem proprietários nem permissões. O banco analise é inicializado em UTF-8 com locale C. Ausência de papéis, extensões ou ferramentas compatíveis pode impedir a restauração. Scripts de cluster pg_dumpall continuam bloqueados.
- Para PGDATA 17 ou 18, use uma cópia offline integral gerada pelo pg_basebackup com manifesto, backup_label e WAL local. O gerenciador rejeita tablespaces externos e sinais de recuperação especial. Ele verifica a cópia com pg_verifybackup, recompõe diretórios de trabalho e substitui as configurações de servidor e autenticação somente no volume privado. Requer acesso local ao banco postgres pelo papel postgres. Tar físico, outras séries físicas, recuperação externa e configurações específicas permanecem fora deste fluxo.
- O SHA-256 é conferido sobre a cópia antes de iniciar o banco. A verificação final consulta a versão do servidor. Não valida equivalência de objetos, registros ou permissões.

### Persistência e recuperação

O papel está no tipo da operação em operacoes. A origem dessa operação identifica o workspace e o destino registra a série solicitada. ambientes_studio guarda o ID do contêiner, a versão, a retenção manual e os estados. Não há migração de schema nem armazenamento de senhas. O gerenciador bloqueia um segundo ambiente ativo do mesmo papel por workspace.

Fechar o aplicativo mantém os ambientes concluídos e pode deixar contêineres em execução. Cancelar durante a criação solicita a limpeza da instância parcial. Após interrupção abrupta, confira o histórico e os contêineres no Docker antes de repetir. Nenhuma operação é retomada automaticamente. Não remova contêineres diretamente pelo Docker pois o vínculo local pode ficar indisponível. O Inspector do Migration Studio mantém seu fluxo separado.

## Etapa 4 · Análise de compatibilidade

Em **Backup Upgrade**, selecione o workspace, inicie a origem e o destino e clique em **Verificar** em cada painel. Em **Compatibilidade entre ambientes**, clique em **Analisar compatibilidade**. É possível cancelar ou continuar navegando. Use o histórico para consultar uma execução concluída e filtre pelo resultado de cada verificação.

O Studio usa o último inventário concluído e os ambientes retidos desse workspace. Verifica o ID completo, rótulo, isolamento de rede, atividade e versão do servidor antes de aceitar as evidências. O serviço executa consultas fixas ao catálogo via psql no socket privado. A transação é somente leitura e termina ao fechar a sessão. Não há execução de SQL do dump, instalação de extensões, restauração ou seleção de estratégia nessa etapa.

### Interpretação do relatório

- **Incompatível** identifica um impedimento nas condições observadas, como destino sem avanço de série, objetos de aplicação detectados no destino ou extensão ausente da imagem. Tabelas com WITH OIDS são sinalizadas para destinos a partir da [versão 12](https://www.postgresql.org/docs/12/release-12.html).
- **Revisão necessária** indica que a decisão exige mais evidências. Exemplos incluem versão original desconhecida, locale divergente, papéis ausentes e extensão disponível apenas em outra versão.
- **Atenção** registra limitações de cobertura e riscos que precisam de teste. O resultado global mantém essas ressalvas mesmo quando as verificações diretas passam.
- **Compatível** vale apenas para o item verificado. Por exemplo, localizar uma versão no [catálogo de extensões](https://www.postgresql.org/docs/17/view-pg-available-extension-versions.html) não garante que a biblioteca carregará.

A verificação compara encoding, LC_COLLATE e LC_CTYPE dos bancos observados. Para dumps lógicos, a cópia usa as configurações da Etapa 3. Para PGDATA, apenas o banco postgres é consultado e a presença de outros bancos exige revisão. O relatório inclui os proprietários encontrados pelo Analyzer, papéis do servidor, tablespaces, índices inválidos, restrições sem validação, rotinas, tipos, operadores, triggers, regras, collations e sinais de bibliotecas externas. Os totais consideram namespaces fora do sistema e podem incluir objetos de extensões. A análise não comprova equivalência de ACLs, compatibilidade de cada definição, ABI, comportamento de SQL dinâmico nem suporte da aplicação.

O histórico é uma fotografia datada. Refaça a consulta se mudar o inventário, as imagens ou a configuração. O estado Completed da operação indica que o relatório foi produzido, inclusive quando há incompatibilidades. Uma falha mantém os relatórios anteriores. A tabela local riscos_studio armazena uma entrada cifrada por execução, vinculada ao workspace, ao inventário, ao SHA-256 da importação e aos IDs dos dois ambientes. A análise não relê o arquivo original.

Cada consulta tem limite de 20 segundos e 4 MiB de saída. O par tem prazo de um minuto. Acima de 1.000 papéis ou extensões instaladas, ou de 5.000 versões disponíveis no destino, a consulta falha explicitamente. As amostras de nomes são limitadas. O relatório não constitui aprovação para executar uma atualização.

## Etapa 5 · Seleção de estratégia

1. Inicie os ambientes do workspace e execute **Analisar compatibilidade**. Relatórios anteriores à Etapa 5 continuam disponíveis. Gere outro para obter uma recomendação.
2. Em **Estratégia de atualização**, confira o formato, as versões dos ambientes, a recomendação, as pendências e os motivos de indisponibilidade.
3. Se preferir outra opção elegível, selecione-a e clique em **Salvar estratégia**. Para voltar à recomendação, selecione **Usar recomendação automática** e salve. A escolha vale apenas para esse relatório.
4. Se o ambiente, inventário ou diagnóstico mudou, confira a origem e o destino e refaça a análise. A escolha anterior fica no histórico.

### Regras de preferência

| Entrada | Primeira opção | Verificações pendentes |
|---|---|---|
| SQL de um banco | Restauração lógica com psql do destino | Revisar instruções legadas, papéis e permissões |
| Custom, Tar lógico ou Directory | Restauração lógica com pg_restore do destino | Confirmar leitura do arquivo pela ferramenta de destino e dependências externas |
| PGDATA já recuperado, com um banco fora dos templates | pg_upgrade em modo cópia, condicionado à configuração e às ferramentas | Comprovar acesso conjunto aos volumes e binários, arquitetura, bibliotecas, espaço e pg_upgrade --check |

A reexportação com pg_dump da origem e pg_restore do destino é uma alternativa para esses formatos quando os dois binários são identificados. Ela pode ser recomendada se a opção preferencial estiver indisponível. A cópia restaurada pode ter perdido dados de propriedade ou privilégios. Revise também objetos globais. Uma incompatibilidade do relatório impede todas as escolhas, inclusive manuais. Itens de revisão permanecem pendentes mesmo após salvar uma preferência.

A matriz considera origens a partir da 9.2 e séries de destino superiores entre 17 e 19, conforme os manuais de [17](https://www.postgresql.org/docs/17/pgupgrade.html), [18](https://www.postgresql.org/docs/18/pgupgrade.html) e [19](https://www.postgresql.org/docs/19/pgupgrade.html). A cobertura prática depende da Etapa 3. Por exemplo, o Studio recupera PGDATA 17 e 18 sob condições específicas, sem suporte à recuperação física de 9.3. Para SQL de 9.3 com destino 18, a primeira opção é psql, sem exigir versões intermediárias. SQL Cluster e Tar físico continuam fora do fluxo de preparação individual.

O backend consulta os binários com --version dentro dos contêineres isolados. A recomendação e os motivos integram o relatório cifrado em riscos_studio. O binding EscolherEstrategia recebe somente o identificador do relatório e um código. Ao salvar, a aplicação valida os vínculos e compara as evidências atuais dos catálogos e ferramentas com o relatório mais recente. A preferência e a auditoria são gravadas em uma transação. O SHA-256 é o da importação, sem nova leitura do backup. O diagnóstico não comprova ausência de mudanças nos dados.

Esta etapa não gera plano, não executa pg_upgrade --check, não cria arquivos de dump, não altera bancos e não aprova a execução. Não há opção de hard links.

## Etapa 6 · Plano, simulação e aprovação

No **Backup Upgrade**, abra o relatório de compatibilidade mais recente. Inicie e verifique os dois ambientes. Use a recomendação automática ou salve uma preferência elegível. Clique em **Gerar plano e simular**. A operação roda em segundo plano, informa a etapa atual e aceita cancelamento. Cada simulação concluída cria um novo plano com ID próprio no histórico do relatório.

O Studio revalida o vínculo com o inventário, os ambientes, as versões das ferramentas e as evidências de compatibilidade. Confere novamente o formato e o SHA-256 do arquivo ou diretório original por streaming. Ele precisa continuar acessível no caminho importado. O processo consulta o tamanho do banco de origem e o espaço livre do volume de destino. Falhas de leitura, arquivo alterado ou catálogo divergente impedem a geração. Consulte o histórico de operações para ver o erro.

### O que a simulação verifica

| Estratégia | Verificação adicional | Limite |
|---|---|---|
| SQL individual | Triagem estrutural e disponibilidade de psql | Não executa o script, nem em transação. Não garante sintaxe ou compatibilidade de cada comando |
| Custom, Directory e Tar lógico | Uma cópia temporária isolada usa a imagem do destino para listar o catálogo e ler o conteúdo com pg_restore para descarte | Não conecta a um banco. Não testa criação de objetos ou carga dos dados |
| Reexportação | pg_dump --schema-only da origem para descarte, com espera limitada por locks | Não gera um arquivo reutilizável nem testa dados ou restauração |
| Física | Diagnóstico preliminar e identificação dos pré-requisitos de pg_upgrade em modo cópia | pg_upgrade --check exige cópias privadas em um contêiner descartável. Falha de verificação bloqueia a aprovação |

A reserva de disco é uma estimativa de duas vezes o maior tamanho entre o backup e o banco restaurado, mais 256 MiB. Para reexportação, soma-se mais uma vez o tamanho do banco. Espaço inferior bloqueia a aprovação. A estimativa não é uma reserva real e não cobre todas as variações de compressão, WAL, índices, espaço do host ou limites de volumes distintos. Tempo e memória necessários não são estimados sem medições confiáveis.

### Revisão

Confira o nome, o SHA-256, os identificadores dos ambientes, as versões, a estratégia, as etapas previstas, os resultados da simulação, os riscos e a recuperação. Para aprovar, abra **Aprovar plano** e digite APROVAR seguido de espaço e do ID indicado. Essa confirmação registra a revisão do operador, inclusive dos riscos manuais. Ela não dispensa pré-requisitos técnicos nem inicia a atualização.

Somente o plano mais recente do relatório atual pode ser aprovado. A aprovação repete a simulação e recusa duplicidade, impedimentos ou diferenças nas evidências. O espaço livre pode oscilar se a reserva continuar atendida. A interface mantém os valores medidos na geração. Refaça a simulação após alterações. A aprovação histórica não certifica o estado futuro dos ambientes nem a igualdade dos registros.

O SQLite local guarda o documento cifrado em planos_studio, vinculado ao relatório. A criação e a aprovação geram operações e eventos de auditoria. O histórico continua disponível ao reabrir o aplicativo. Nenhuma etapa prevista é executada pelo planejador. Mantenha uma cópia independente do backup e preserve a origem até validar um eventual destino.

## Etapa 7 · Execução no destino isolado

1. Selecione o workspace e confira o relatório mais recente. Prepare os ambientes e salve a estratégia desejada.
2. Gere e aprove o plano. Para um plano físico anteriormente bloqueado, gere outro para realizar a verificação conjunta.
3. Confira a origem, o destino, o SHA-256, os riscos e as revisões manuais. Use apenas cópias de procedência conhecida. Dumps podem executar comandos dentro do contêiner.
4. Clique em **Executar atualização** e digite EXECUTAR seguido de espaço e do ID do plano. A aprovação por si só não dispara operações de escrita.
5. Acompanhe **Etapas e registros**. Reabra o mesmo relatório e plano para consultar a execução anterior. A operação roda em segundo plano, com limite de duas horas e registros de progresso sem percentuais artificiais.

O worker confere novamente a aprovação, o inventário, o relatório, os ambientes do workspace, a preferência, as ferramentas, o espaço e o arquivo. Repete a simulação e recusa alterações nas evidências. A verificação do catálogo de destino procura relações, rotinas, tipos e operadores de aplicação. Ela não substitui uma comparação completa de schemas. Não use esses contêineres fora do Studio.

### Estratégias

- SQL individual é copiado por streaming com nova conferência de SHA-256 e executado por psql com ON_ERROR_STOP. O script pode ter efeitos parciais.
- Custom, Tar e Directory são copiados e lidos integralmente por pg_restore para descarte antes da restauração com interrupção no primeiro erro. O destino usa o banco analise. Nos arquivos e na reexportação, a lista de restauração tem limite de 64 MiB. Se o catálogo legado incluir a criação do schema public já fornecido pelo destino, o executor comenta apenas essa entrada na lista privada e registra a decisão.
- Na reexportação, pg_dump da origem produz um arquivo Custom enviado por fluxo entre os contêineres. O arquivo intermediário fica no volume privado de destino. pg_restore ignora proprietários e ACLs nas duas rotas de arquivo. Confira permissões, papéis e tablespaces separadamente.
- PGDATA requer pg_basebackup integral 17 ou 18 com WAL, manifesto e as restrições da Etapa 3. A seleção de imagens prefere Bookworm quando presente. O servidor antigo é recuperado em uma cópia temporária e parado de forma limpa. Os binários, arquivos de suporte e dados dessa cópia seguem para um diretório privado no contêiner de trabalho, sem montagem do host. O Studio usa initdb compatível com o estado dos checksums e exige pg_upgrade --check nas simulações e outra vez no destino antes de pg_upgrade em modo cópia. Não usa hard links. O cluster vazio é parado e guardado dentro do volume, e o banco resultante é postgres. A origem retida permanece separada. Bibliotecas ausentes, incompatibilidade de plataforma ou configuração impedem o procedimento. O teste real cobre 17 Bookworm para 18 Bookworm com locale C. Não há cobertura real de 19 nem suporte a PGDATA físico 9.3.

### Falhas, retenção e recuperação

A tabela execucoes_studio reserva plano e destino com chaves únicas antes da primeira gravação. Etapas, resultados e eventos ficam em operacoes. Os checkpoints indicam o que foi concluído e não são posições de retomada. Saída SQL e stderr bruto não são registrados. Os processos de restauração registram duração ao concluir e código de saída quando disponível.

Falhas ou cancelamentos anteriores à reserva permitem nova tentativa após revisar a causa. Após a reserva, qualquer falha exige recuperação. O worker tenta parar apenas o destino parcial, sem excluir evidências. Após encerramento abrupto, confira diretamente o estado dos contêineres, pois um processo do Docker pode continuar ativo. Nunca retome inserções às cegas. Preserve o arquivo, a origem e o histórico. Remova o destino parcial apenas após revisão, crie outro e refaça a análise, o plano e as confirmações. A remoção elimina também os arquivos intermediários do volume. Não há rollback automático.

Completed confirma a conclusão das ferramentas, atualização de estatísticas com vacuumdb e leitura do catálogo na versão esperada. Não certifica igualdade de registros, objetos, sequências ou segurança de permissões. Prossiga para a validação antes de remover os ambientes.

## Etapa 8 · Validação, relatório e exportação

1. Em **Backup Upgrade**, abra o plano executado e mantenha ativos e sem escritas os dois ambientes originais. O Studio verifica os identificadores registrados na reserva, o workspace, a aprovação e as versões. Outro ambiente da mesma série não substitui o original.
2. Clique em **Validar atualização**. A tarefa pode ser cancelada. Cada comando de leitura tem limite de dez minutos e o trabalho completo de duas horas.
3. Revise a grade de tabelas, as divergências e as ressalvas. Use **Salvar relatório completo em JSON** para consultar todos os itens. A tela mostra até 30 mensagens. Cada nova conferência cria um relatório independente, cifrado na tabela SQLite `validacoes_studio`, com o plano, a execução, os horários, durações e resultados. O histórico de operações guarda cancelamentos e falhas. O JSON exportado contém nomes de objetos e metadados técnicos. Proteja o arquivo.
4. Após uma conferência sem divergências impeditivas, use **Exportar banco atualizado** e escolha um nome novo com extensão `.dump`. A exportação repete a conferência. O pg_dump do destino produz um arquivo Custom por streaming, sem sobrescrever arquivos. O Studio lê a saída com pg_restore para descarte e registra o SHA-256 nos eventos. Isso não equivale a testar uma restauração. O arquivo contém dados sem criptografia. Use armazenamento protegido e descarte saídas parciais após encerramento inesperado.

### Cobertura

- O escopo é um banco por ambiente, `analise` para restauração lógica e `postgres` para a cópia física. O Studio compara schemas, relações, colunas, definições de views, índices, constraints, gatilhos, assinaturas e corpos de rotinas, tipos, enums e versões de extensões. O inventário inclui entradas de permissões e tem limite de 100 mil entradas e 32 MiB por ambiente.
- A comparação verifica o estado do destino, índices inválidos e restrições não validadas. Com estrutura compatível, consulta last_value e is_called sem avançar sequências e verifica referências do destino por chave estrangeira, inclusive composta. A consulta usa igualdade SQL e pode exigir revisão para operadores personalizados.
- Cada tabela física comum é lida com ONLY, inclusive partições individuais, sem somar herança duas vezes. Os totais abrangem somente as tabelas comparadas. A serialização JSON das linhas inclui NULL e duplicatas. O servidor ordena pela representação textual em collation C e o Go calcula SHA-256 em fluxo. Não são persistidas linhas. A ordenação pode consumir espaço temporário elevado. Não há snapshot global entre bancos ou tabelas. Diferenças de representação entre versões podem gerar alertas legítimos de revisão.
- Uma divergência impede a exportação. Falhas de leitura exigem intervenção. Mesmo quando os itens conferem, o resultado é CompletedWithWarnings pelo escopo limitado. Revise papéis, permissões efetivas, parâmetros de sequência, definições complexas de tipos, dependências, large objects, conteúdo de materialized views, tabelas externas e demais bancos separadamente. O Studio não corrige diferenças nem promove o destino para produção.
