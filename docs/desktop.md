# MigrateX Desktop

## Primeiro acesso

Execute `bin\MigrateX-Setup-x64.exe` no Windows x64 com WebView2 Runtime instalado. A instalação por usuário fica em `%LOCALAPPDATA%\Programs\MigrateX`. Abra **MigrateX Desktop** pelo menu Iniciar. Para testar sem instalação, execute `cmd\migratex-desktop\build\bin\MigrateX.exe`. O pacote local ainda não possui assinatura digital.

1. Em **Conexões**, cadastre um PostgreSQL. Use um nome simples sem espaços e informe host, porta, banco, usuário e senha. Para desativar TLS em desenvolvimento local, use o IP literal `127.0.0.1`. Para acesso remoto, use um host compatível com o certificado e TLS com verificação completa.
2. Salve e teste a conexão. Confira a versão detectada e abra o explorador. A consulta de dados lê 50 linhas por página e abrevia valores extensos. Atualizações concorrentes podem alterar a paginação.
3. Em configurações, escolha uma pasta de projeto confiável para usar migrations existentes. Por padrão, o aplicativo prepara `%LOCALAPPDATA%\MigrateX\Projeto\migratex.yaml` e `migrations\`. O cadastro do Desktop é independente do perfil Web.
4. Para upgrade lógico, selecione a pasta dos binários PostgreSQL com `pg_dump` e `pg_restore`. Esses programas são instalados separadamente. Confira o [guia de upgrade](upgrade/overview.md) e revise o plano antes de confirmar. Um arquivo `upgrade.yaml` do projeto tem precedência sobre a configuração automática.

Use Ctrl+K para buscar páginas, conexões ou operações. Navegue com as setas, abra com Enter e feche com Esc. Em **Configurações → Aparência**, escolha claro, escuro ou o tema do sistema. A preferência fica no dispositivo.

O botão **Testar conexão** usa o cadastro salvo. Salve as edições antes de testar. Uma falha genérica indica que o serviço não detalhou a causa. Confira endereço, porta, TLS e credenciais. Ao editar, informe a senha novamente se mudar host, porta, usuário ou TLS.

Use Ctrl+1 a Ctrl+5 para painel, conexões, explorador, migrations e operações. Ctrl+, abre os ajustes. Trocar de tela preserva o trabalho em segundo plano. Aguarde a conclusão antes de encerrar. Depois de uma interrupção, consulte as operações que exigem recuperação e inspecione o banco antes de repetir qualquer ação.

## Database Migration Studio

Abra **Migration Studio** para importar um dump PostgreSQL e consultar seu inventário. Use o **Database Inspector** para explorar as linhas em modo de leitura. Cada restauração mantém um volume Docker local até a remoção explícita. O [guia de importação](studio.md) descreve a preparação do Docker local, os formatos aceitos, a confirmação da restauração e os limites do isolamento.

## Arquitetura e proteção

Wails incorpora os recursos React compilados pelo Vite. Os métodos Go em `internal/desktop` chamam os serviços compartilhados com a Web diretamente, sem escutar uma porta HTTP. Eventos do Wails sinalizam mudanças. O SQLite local mantém histórico e estado. O Core permanece independente da janela.

No Windows, o perfil fica em `%LOCALAPPDATA%\MigrateX`. A chave que protege as senhas com AES-GCM fica protegida pelo DPAPI do usuário. No Linux, o aplicativo requer uma sessão com Secret Service e secret-tool. Preserve a chave e restrinja o acesso ao perfil.

## Backup e restauração

Em configurações, gere um arquivo criptografado `.mxb` antes de alterações importantes. Ele preserva um instantâneo da base SQLite local. Faça cópias independentes dos bancos externos, scripts SQL, YAML, logs e artefatos de upgrade. A recuperação depende da chave original e do mesmo contexto de usuário.

Selecione o backup para restaurar, confirme e reinicie. O aplicativo verifica a integridade e a versão da base antes da troca e preserva a anterior em `anterior-*.db`. Em caso de corrupção que impeça abrir a janela, feche todas as instâncias, copie o perfil completo para local seguro e coloque uma cópia do backup como `restaurar.mxb` na raiz do perfil. Se a validação falhar, preserve os arquivos para diagnóstico. Nunca exclua a chave para tentar reiniciar.

## Compilação e testes

Use Go 1.27.5, Node com npm, Wails CLI v2.17.3 e NSIS 3 no PATH. Na raiz do projeto, em PowerShell, execute

```powershell
.\build\desktop\windows.ps1
go test ./...
go vet ./...
go build ./...
go build -tags desktop,production,desktop_e2e -ldflags "-H windowsgui" -o bin/mx-ensaio.exe ./cmd/migratex-desktop
Set-Location web
node desktop.e2e.cjs
```

Compile o frontend incorporado antes do ensaio. A variante de teste automatiza a janela em perfil temporário. Distribua somente a versão gerada pelo script de instalação.

O script `sh build/desktop/linux.sh` prepara um DEB em ambiente Linux com GTK 3, WebKit2GTK 4.1 e dpkg-deb. Esse pacote ainda precisa de validação em Linux. Não há distribuição macOS.

## Limites desta versão

O suporte atual é PostgreSQL. A comparação e o plano de alterações cobrem um subconjunto do catálogo, com alterações aditivas de colunas. A transferência exige destino compatível e vazio e usa COPY transacional. Não há retomada por checkpoint, atualização automática do aplicativo ou replicação lógica. Use um ambiente descartável para testar cada procedimento antes de operar em produção.
