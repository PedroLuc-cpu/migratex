# Database Migration Studio · Etapa 1

O Studio importa por referência. Cada importação cria um workspace no Desktop e associa o arquivo ou diretório a uma assinatura SHA-256. Preserve o original em local seguro. A cópia da base administrativa não inclui os arquivos de backup.

## Preparação

Use Docker local com contêineres Linux, acesso por socket Unix ou pipe local do Windows e uma imagem PostgreSQL de confiança. Confira o contexto antes de iniciar. O aplicativo não instala nem baixa imagens automaticamente.

```shell
docker context show
docker pull postgres:18-bookworm
```

## Importar e verificar

1. Abra **Migration Studio** e selecione **Importar arquivo** ou **Selecionar diretório**. Também é possível soltar um único backup na área de importação. O seletor de diretórios espera a pasta que contém `toc.dat`.
2. Consulte formato, tamanho, data, versão de origem quando disponível e SHA-256. Em **Histórico da operação**, acompanhe os bytes lidos, consulte falhas ou solicite cancelamento. Há duas leituras na importação, uma para obter a assinatura e outra para validar a cópia.
3. Confira a origem antes de escolher **Restaurar em isolamento**. Digite o identificador do workspace solicitado. Um dump pode executar código. Use apenas backups confiáveis. O isolamento reduz o impacto e não substitui a revisão de segurança.
4. O Studio relê o backup e rejeita mudanças de formato, tamanho ou assinatura antes de executar SQL. Para trabalhar com outra versão do arquivo, faça nova importação.
5. Após a restauração, consulte a grade por schema, objeto e tipo. Use os controles da grade para filtrar, ordenar e paginar. A seleção de restauração permite recuperar inventários anteriores.

## O que cada validação cobre

| Formato | Verificação preliminar |
| --- | --- |
| Custom e tar do pg_dump | Assinatura de formato, catálogo com pg_restore e leitura da exportação para descarte |
| Directory do pg_dump | Cabeçalho de toc.dat, arquivos regulares reconhecidos e leitura com pg_restore |
| SQL textual do pg_dump | Marcadores de início e término. O estado permanece como aviso até testar a restauração |

Para arquivos, o SHA-256 usa os bytes originais. Para diretórios, a assinatura percorre nomes em ordem lexical e adiciona, para cada parte, o nome, dois-pontos, tamanho decimal, dois-pontos e os bytes. O Studio não segue links nas entradas do diretório. A extensão do arquivo não define seu formato. Scripts avulsos, dumps globais, backups físicos, SQL com compressão externa e outros SGBDs não fazem parte desta etapa.

## Isolamento e recuperação

O backend transfere o backup em fluxo para um volume temporário do Docker. Não monta pastas do usuário, não publica portas e usa rede desabilitada. O processo roda como postgres, com sistema de arquivos raiz somente leitura, sem capacidades adicionais e com limites de 2 CPUs, 2 GiB e 128 processos. O limite de tempo do worker é de duas horas. A verificação inicial exige espaço livre de duas vezes o tamanho da entrada mais 256 MiB. Dumps comprimidos podem exigir muito mais espaço.

A restauração usa um banco novo chamado `analise` acessível pelo socket interno. Para arquivos estruturados, pg_restore ignora proprietários e privilégios. SQL textual passa pelo psql com parada em erro. Dependências, papéis ausentes, extensões, versões incompatíveis ou referências a outros bancos podem impedir a restauração. Uma restauração bem-sucedida não certifica consistência semântica dos registros nem equivalência de permissões.

O contêiner e o volume anônimo são descartados após a operação. Um processo temporizador limita a vida normal do contêiner a 7.500 segundos mesmo se o Desktop parar. Após interrupção inesperada, confira o histórico e o Docker local antes de repetir. A aplicação não retoma uma restauração automaticamente.

O SQLite do perfil mantém o caminho cifrado em `fontes_studio`, a importação, as tentativas, os eventos e os inventários em `operacoes`. Não armazena os registros restaurados. O inventário é uma fotografia limitada a 5.000 objetos, com indicação de recorte. Abrange relações e rotinas do catálogo, alguns tipos e extensões. As contagens de índices, colunas e restrições são por objeto. O banco temporário não permanece disponível para consulta de linhas. A análise de dados, o editor, a reconciliação e a restauração em ambientes conectados não estão disponíveis nesta etapa.

## Testar no Windows

Com a imagem instalada, execute na raiz em PowerShell

```powershell
$env:MIGRATEX_STUDIO_E2E = "1"
go test -count=1 -v ./internal/studio
```

Com a mesma variável, siga o [ensaio WebView2](desktop.md#compilação-e-testes). O executável exclusivo de testes usa uma entrada SQL temporária para dispensar o seletor nativo. Verifica a confirmação, o inventário na janela e sua persistência após reiniciar. A variante de distribuição exclui essa entrada de teste.
