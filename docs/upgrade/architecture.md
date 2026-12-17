# Arquitetura

`internal/upgrade` define Banco, Plano, Operacao, Estrategia, Analisador e Validador. O Servico coordena planejamento, persistência, exclusão mútua e execução. O adaptador em `postgres` usa pgx para inspeções em transações de leitura com snapshot repetível. Cada estratégia cria e verifica seu próprio formato de backup. A função Relatar produz Markdown ou JSON.

Cobra e `internal/upgradeweb` usam o mesmo serviço. O painel é incorporado ao executável com embed para dispensar arquivos públicos externos. Não existe dependência da tabela de migrations.

Planos e operações são documentos JSON locais gravados por substituição de arquivo temporário. A assinatura SHA-256 exclui o ID aleatório e as estimativas voláteis de tamanho. A análise repete as verificações de espaço. O hash detecta alterações acidentais, sem autenticar o autor. Restrinja o diretório ao operador e arquive cópias externas dos relatórios.

Os arquivos de reserva por cluster protegem processos com o mesmo diretório de estado. Na estratégia lógica, sessões mantêm advisory locks no banco de cada ponta. Essas proteções não impedem escritas da aplicação ou de ferramentas externas.
