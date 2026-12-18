export const desktop = import.meta.env.MODE === "desktop";
type Resposta = { Valor: unknown; Erro: string; Codigo: number };
type Metodo = (...args: unknown[]) => Promise<Resposta>;
type Ambiente = {
  Projeto: string;
  Pasta: string;
  Ferramentas: string;
  Versao: string;
};
interface Nativo {
  ImportarBackup: Metodo;
  RestaurarBackup: Metodo;
  ListaStudio: Metodo;
  VersoesPostgres: Metodo;
  Runtimes: Metodo;
  ModoPostgres: Metodo;
  InstalarPostgres: Metodo;
  CompararAmbientes: Metodo;
  RiscosBackup: Metodo;
  EscolherEstrategia: Metodo;
  ExecutarBackup: Metodo;
  ValidarBackup: Metodo;
  RelatorioFinal: Metodo;
  PlanejarBackup: Metodo;
  PlanoBackup: Metodo;
  PrepararAmbiente: Metodo;
  AnalisarBackup: Metodo;
  InventarioBackup: Metodo;
  Inspecionar: Metodo;
  Pronto(): Promise<boolean>;
  Ambiente(): Promise<Ambiente>;
  SelecionarFerramentas(): Promise<string>;
  SelecionarProjeto(): Promise<string>;
  Backup(): Promise<string>;
  Restaurar(): Promise<boolean>;
  Copiar(texto: string): Promise<void>;
  Exportar(nome: string, texto: string): Promise<boolean>;
  AbrirPasta(tipo: string): Promise<void>;
  Dados: Metodo;
  ListarConexoes: Metodo;
  TestarConexao: Metodo;
  GravarConexao: Metodo;
  ExcluirConexao: Metodo;
  Catalogo: Metodo;
  Resumo: Metodo;
  Migracoes: Metodo;
  CriarMigracao: Metodo;
  Atualizacoes: Metodo;
  Operacoes: Metodo;
  Operacao: Metodo;
  Cancelar: Metodo;
  Iniciar: Metodo;
  Auditoria: Metodo;
}
declare global {
  interface Window {
    go?: { desktop: { Servicos: Nativo } };
    runtime: {
      EventsOn: (
        nome: string,
        ouvinte: (op: import("./api").Op) => void,
      ) => () => void;
      OnFileDrop(
        fn: (x: number, y: number, caminhos: string[]) => void,
        alvo: boolean,
      ): void;
      OnFileDropOff(): void;
      Quit: () => void;
    };
  }
}
export function local() {
  const s = window.go?.desktop.Servicos;
  if (!s)
    throw Error("Integração nativa indisponível. Reinicie o MigrateX Desktop.");
  return s;
}
export async function resultado<T>(p: Promise<Resposta>): Promise<T> {
  const r = await p;
  if (r.Erro) throw Error(r.Erro);
  return r.Valor as T;
}
export async function chamar<T>(
  recurso: string,
  corpo: unknown,
  metodo: string,
  confirmar: string,
): Promise<T> {
  const s = local();
  const [caminho, argumentos] = recurso.split("?");
  const [area, id, acao] = caminho.split("/");
  switch (area) {
    case "session":
      return { admin: true } as T;
    case "dashboard":
      return resultado(s.Resumo());
    case "audit":
      return resultado(s.Auditoria());
    case "connections":
      if (acao === "test") return resultado(s.TestarConexao(id));
      if (metodo === "DELETE")
        return resultado(s.ExcluirConexao(id, confirmar));
      if (metodo === "PUT" || metodo === "POST")
        return resultado(s.GravarConexao(id || "", corpo));
      return resultado(s.ListarConexoes());
    case "databases":
      return resultado(s.Catalogo(id, ""));
    case "migrations":
      return resultado(
        metodo === "POST"
          ? s.CriarMigracao((corpo as { Nome: string }).Nome)
          : s.Migracoes(new URLSearchParams(argumentos).get("id")),
      );
    case "upgrades":
      return resultado(s.Atualizacoes());
    case "operations":
      if (acao === "cancel") return resultado(s.Cancelar(id));
      if (metodo === "POST") return resultado(s.Iniciar(corpo));
      return resultado(id ? s.Operacao(id) : s.Operacoes());
    default:
      throw Error("Recurso indisponível no Desktop");
  }
}
