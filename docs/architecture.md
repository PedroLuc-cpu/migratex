# Arquitetura da Etapa 1

## Interface de linha de comando

O pacote `cmd/migrate` controla o código de saída do processo e exibe cada erro uma única vez. Em `internal/cli`, cada função que cria um comando Cobra mantém os valores das opções no próprio comando.

A constante `cli.Versao` define a versão da ferramenta. A opção `-X` do vinculador do Go exige uma variável do tipo `string`. Para definir a versão com `-ldflags` em uma etapa futura, o processo de publicação poderá usar uma variável no ponto de entrada e passar seu valor à CLI, mantendo a constante como padrão.

## Configuração

No pacote `internal/config`, a função `CarregarLocal` valida o YAML e resolve os caminhos relativos com base na localização do arquivo de configuração. A função `Carregar` também expande as variáveis de ambiente na string de conexão (DSN).

Essa separação permite criar arquivos locais sem fornecer credenciais do banco de dados.

## Criação de migrations

A função `Criar` do pacote `internal/migration` recebe o horário como argumento. Assim, os testes podem usar um instante fixo para verificar as versões geradas.

Antes de gravar os arquivos, a função valida o diretório. Em seguida, cria cada arquivo em modo exclusivo para evitar sobrescritas. Se ocorrer uma falha de gravação ou fechamento, a função tenta remover os arquivos criados pela operação. Se a criação do DOWN falhar, ela também remove o UP recém-criado. Eventuais erros de limpeza são retornados junto com o erro original.

Como as duas gravações são independentes, outro processo pode ver apenas um dos arquivos durante a criação. Uma interrupção abrupta também pode deixar um par incompleto. Para evitar conflitos, execute uma criação por vez em cada diretório.

## Descoberta e ordenação

A função `Descobrir` do pacote `internal/migration` aproveita a ordenação por nome de arquivo que `os.ReadDir` garante. Como as versões têm largura fixa e começam pelo ano, a ordem alfabética das versões válidas coincide com a ordem cronológica. Isso permite comparar as versões como texto.

Os arquivos da mesma versão ficam lado a lado. A função percorre a lista uma vez para agrupá-los e depois verifica se cada grupo contém um UP e um DOWN. A descoberta usa apenas os nomes e metadados dos arquivos, sem ler o conteúdo SQL.

O código que chama a função pode usar `errors.Is` para distinguir arquivos inválidos, versões duplicadas, pares incompletos e diretórios inexistentes.
