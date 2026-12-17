# Backup e recuperação

Mantenha uma cópia independente e teste sua restauração em ambiente isolado antes da janela. Cada execução cria seu próprio backup no diretório da operação. O relatório registra formato, caminho, tamanho, horário, SHA-256 e resultado da verificação. Proteja esse diretório como protegeria o banco. O conteúdo pode incluir dados pessoais, segredos e arquivos de configuração.

Após a conclusão, use `migrate upgrade verify-backup OP-ID` para repetir a conferência do artefato local. O comando exige o mesmo caminho e binário do plano e preserva o relatório original. O resultado descreve a conferência atual, sem substituir um ensaio de restauração.

## Lógico

O arquivo banco.dump passa por leitura do índice e geração completa do script para um dispositivo nulo. O serviço compara o hash antes de restaurar. Isso detecta diversos danos no arquivo, mas não demonstra que as extensões e permissões funcionarão. Para ensaiar, restaure em outro banco vazio com as mesmas roles e execute as verificações da aplicação.

Em falha, mantenha a aplicação na origem. Confirme o estado da transação e preserve evidências antes de provisionar outro destino.

## Físico

[pg_basebackup](https://www.postgresql.org/docs/17/app-pgbasebackup.html) gera uma cópia plain com WAL. [pg_verifybackup](https://www.postgresql.org/docs/17/app-pgverifybackup.html) confere o manifesto e arquivos. O hash registrado corresponde ao manifesto. Teste a inicialização de uma cópia isolada e confira os arquivos de configuração externos.

Se houver interrupção, confirme processos, portas e diretórios pelos logs. Isole o destino. Só retorne ao cluster antigo depois de verificar sua integridade e reconciliar qualquer escrita recebida no novo ambiente. Não execute scripts de exclusão automaticamente. O serviço não realiza rollback universal.
