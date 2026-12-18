# Database Migration Studio · Etapa 2 · Database Inspector

No Desktop Windows x64, o [PostgreSQL nativo](upgrade/backup-studio.md) permite usar backups lógicos confiáveis sem Docker. Instale a série 18 em Configurações. Os passos com Docker descrevem o modo alternativo.

O Studio importa por referência. Cada importação cria um workspace no Desktop e associa o arquivo ou diretório a uma assinatura SHA-256. Preserve o original em local seguro. A cópia da base administrativa não inclui os arquivos de backup.

## Preparação

Use Docker local com contêineres Linux, acesso por socket Unix ou pipe local do Windows e uma imagem PostgreSQL de confiança. Confira o contexto antes de iniciar. O aplicativo não instala nem baixa imagens automaticamente.

```shell
docker context show
docker pull postgres:18-bookworm
```

## Importar e verificar

1. Abra **Migration Studio** e selecione **Importar arquivo** ou **Selecionar diretório**. Também é possível soltar um único backup na área de importação. O seletor de diretórios espera a pasta que contém `toc.dat`.
2. Consulte formato, tamanho, data, versão de origem quando disponível e SHA-256. Em **Histórico da operação**, acompanhe os bytes lidos, consulte falhas ou solicite cancelamento. Para arquivos Custom, Tar lógico e Directory, o Studio lê os dados para assinar e depois para validar a cópia. Scripts SQL passam pela triagem local.
3. Confira a origem antes de escolher **Restaurar em isolamento**. Digite o identificador do workspace solicitado. Um dump pode executar código. Use apenas backups confiáveis. O isolamento reduz o impacto e não substitui a revisão de segurança.
4. O Studio relê o backup e rejeita mudanças de formato, tamanho ou assinatura antes de executar SQL. Para trabalhar com outra versão do arquivo, faça nova importação.
5. Após a restauração, consulte a grade por schema, objeto e tipo. Use os controles da grade para filtrar, ordenar e paginar. A seleção de restauração permite recuperar inventários anteriores.

## O que cada validação cobre

| Formato | Verificação preliminar |
| --- | --- |
| Custom e tar do pg_dump | Assinatura de formato, catálogo com pg_restore e leitura da exportação para descarte |
| Directory do pg_dump | Cabeçalho de toc.dat, arquivos regulares reconhecidos e leitura com pg_restore |
| SQL textual do pg_dump | Marcadores de início e término. O estado permanece como aviso até testar a restauração |

Para arquivos, o SHA-256 usa os bytes originais. Para diretórios, a assinatura percorre nomes em ordem lexical e adiciona, para cada parte, o nome, dois-pontos, tamanho decimal, dois-pontos e os bytes. O Studio não segue links nas entradas do diretório. A extensão do arquivo não define seu formato. Scripts avulsos, SQL com compressão externa e outros SGBDs ficam fora do fluxo. A [triagem de backups](upgrade/backup-studio.md) reconhece scripts de cluster e cópias físicas, mas bloqueia a restauração individual desses formatos.

## Isolamento e recuperação

O backend transfere o backup em fluxo para um volume isolado do Docker. Não monta pastas do usuário, não publica portas e usa rede desabilitada. O processo roda como postgres, com sistema de arquivos raiz somente leitura, sem capacidades adicionais e com limites de 2 CPUs, 2 GiB e 128 processos. O limite de tempo do worker é de duas horas. A verificação inicial exige espaço livre de duas vezes o tamanho da entrada mais 256 MiB. Dumps comprimidos podem exigir muito mais espaço.

A restauração usa um banco novo chamado `analise` acessível pelo socket interno. Para arquivos estruturados, pg_restore ignora proprietários e privilégios. SQL textual passa pelo psql com parada em erro. Dependências, papéis ausentes, extensões, versões incompatíveis ou referências a outros bancos podem impedir a restauração. Uma restauração bem-sucedida não certifica consistência semântica dos registros nem equivalência de permissões.

A validação preliminar usa um contêiner temporário. Uma restauração confirmada cria outro contêiner com volume anônimo, sem temporizador de descarte. A cópia do dump e os dados restaurados permanecem nesse volume, inclusive após fechar o Desktop. Proteja o disco e o acesso ao Docker. Quem controla o Docker pode acessar esses dados. Uma cópia do SQLite não inclui o volume.

Em **Database Inspector**, use **Parar** para desligar o PostgreSQL e o contêiner, **Iniciar** para religá-los e **Reconectar** para verificar a disponibilidade. Parar mantém o espaço ocupado. Para liberar o espaço use **Remover ambiente** e confirme o ID da restauração. A remoção é irreversível. O inventário e o arquivo original permanecem. Cada nova restauração cria um ambiente independente.

O Desktop confere o ID completo do contêiner, a etiqueta da restauração e a rede desativada em cada acesso. Se o Docker estiver desligado, inicie-o e reconecte. Se o volume foi perdido ou o workspace é anterior à Etapa 2, restaure novamente a partir do original. Uma interrupção forçada durante a criação pode deixar recursos no Docker. Confira a etiqueta `migratex.inspecao` e o histórico antes de limpar recursos. Não há retomada automática.

O SQLite do perfil mantém o caminho cifrado em `fontes_studio`, a importação, as tentativas, os eventos e os inventários em `operacoes`. Não armazena os registros restaurados. O inventário é uma fotografia limitada a 5.000 objetos, com indicação de recorte. Abrange relações e rotinas do catálogo, alguns tipos e extensões. As contagens de índices, colunas e restrições são por objeto. A tabela adicional `ambientes_studio` associa o ID de restauração ao workspace, ID Docker, versão, retenção manual, estado e datas de criação, verificação e atualização. Os estados de ambiente são Creating, Restoring, Available, Inspecting, Stopped, Unavailable, Failed, Removing e Removed. A abertura verifica o estado real. A operação original conserva seu próprio resultado. A auditoria registra transições sem filtros ou linhas.

## Inspecionar

- O inventário salvo continua disponível offline. **Localizar** usa o nome e o schema salvos para pesquisar no catálogo vivo. **Atualizar inventário** substitui os metadados do workspace. O explorador agrupa objetos por schema e categoria e retorna até 100 nomes por página. As contagens de objetos são exatas para as categorias exibidas. A estimativa de linhas usa `reltuples` das tabelas físicas. Estatísticas incompletas aparecem como indisponíveis.
- Abra uma tabela para consultar de 1 a 100 linhas por página. Selecione uma coluna para ordenar. Combine filtros com **+ Filtro**, por exemplo duas condições de intervalo sobre a mesma coluna. **Contém** procura texto literal sem diferenciar maiúsculas. Filtros textuais e ordenação sem índice podem exigir varreduras. O tempo limite é de 20 segundos por padrão, configurável entre 1 e 60 segundos. **Cancelar leitura** interrompe a chamada. O servidor também limita o tempo da instrução.
- As leituras usam pgx, uma ponte fixa em Perl presente na imagem Debian e o socket interno do banco `analise`. O papel `mx_leitor` tem leitura de dados e cada consulta abre uma transação somente leitura. Não há senha, porta publicada ou editor SQL. A aplicação reserva uma operação por vez. Os dados são lidos de tabelas físicas individuais com `ONLY`. Abra cada partição separadamente. Views, rotinas e tabelas particionadas têm inspeção de metadados. Políticas de segurança de linha podem impedir a leitura.
- A paginação usa comparação de tuplas com a chave primária como desempate. Sem chave utilizável ou ao ordenar por coluna anulável, usa posição com desempate físico e deslocamento máximo de 10.000. Cada página tem snapshot próprio. Não faça manutenção externa durante a consulta. O identificador físico da linha pode mudar.
- A prévia mostra até 256 caracteres por valor e limita a carga de valores da página a 8 MiB. Para textos extensos ou JSON, abra o valor em partes de 16.384 caracteres. Binários aparecem pelo tamanho. Tipos protegidos e colunas virtuais não são avaliados. A ordenação e os operadores de comparação dependem do suporte do tipo no PostgreSQL.
- O DDL de tabelas e domínios é uma reconstrução parcial. Use as abas para consultar índices e restrições. O texto não representa um script de restauração. O valor da sequência é o último persistido e pode incluir cache. As dependências usam registros do catálogo e podem omitir SQL dinâmico e vínculos indiretos. A aba de relacionamentos usa FKs, estima cardinalidade e sinaliza ciclos diretos. A visualização limita cada lista de vínculos a 2.000 itens.

## Testar no Windows

Com a imagem instalada, execute na raiz em PowerShell

```powershell
$env:MIGRATEX_STUDIO_E2E = "1"
go test -count=1 -v ./internal/studio
```

Com a mesma variável, siga o [ensaio WebView2](desktop.md#compilação-e-testes). O executável exclusivo de testes usa uma entrada SQL temporária para dispensar o seletor nativo. Verifica a confirmação, a reabertura, a leitura de um registro na janela e a proteção da remoção. O teste Go TestInspetor cria um milhão de linhas, mil tabelas auxiliares e uma tabela de 350 colunas no Docker descartável. A variante de distribuição exclui essa entrada de teste.
