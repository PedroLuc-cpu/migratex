import { AjustesPostgres } from "./runtimes";
import {
  CssBaseline,
  AppBar,
  Toolbar,
  Drawer,
  useMediaQuery,
  TextField,
  MenuItem,
  ButtonBase,
  Tooltip,
} from "@mui/material";
import { useTema, type Preferencia } from "./tema";
import { Pesquisa } from "./pesquisa";
import { CampoSenha } from "./dialogos";
import { Activity as PainelAtivo, useEffect } from "react";
import { desktop, local as servicos } from "./desktop";
import { Barra, Preferencias } from "./nativo";
import { useState, lazy, Suspense, Component, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  HashRouter,
  NavLink,
  Routes,
  Route,
  useLocation,
  useNavigate,
} from "react-router-dom";
import {
  ThemeProvider,
  Button,
  IconButton,
  Alert,
  LinearProgress,
} from "@mui/material";
import {
  LayoutDashboard,
  Database,
  Network,
  ArchiveRestore,
  HardDriveDownload,
  Files,
  GitCompareArrows,
  ArrowRightLeft,
  ServerCog,
  Activity,
  FileText,
  Settings,
  Moon,
  Sun,
  LogOut,
  Menu,
  Search,
  ArrowRight,
  LockKeyhole,
  ChevronRight,
} from "lucide-react";
import { QueryClientProvider } from "@tanstack/react-query";
import { api, cliente, autenticar, consulta } from "./api";
import "@fontsource-variable/inter";
import "./estilo.css";
const Studio = lazy(() => import("./studio")),
  Inicio = lazy(() => import("./inicio")),
  Conexoes = lazy(() => import("./conexoes")),
  Explorar = lazy(() => import("./explorar")),
  Migracoes = lazy(() => import("./migracoes")),
  Dados = lazy(() => import("./dados")),
  Upgrade = lazy(() => import("./upgrade")),
  Operacoes = lazy(() => import("./operacoes"));
const itens = [
  ["/", "Visão geral", LayoutDashboard],
  ["/conexoes", "Conexões", Database],
  ["/explorar", "Explorador", Network],
  ...(desktop
    ? [
        ["/studio", "Migration Studio", ArchiveRestore] as const,
        ["/backup-upgrade", "Backup Upgrade", HardDriveDownload] as const,
      ]
    : []),
  ["/migrations", "Migrations", Files],
  ["/comparar", "Comparar schemas", GitCompareArrows],
  ["/transferir", "Transferências", ArrowRightLeft],
  ["/upgrades", "Atualizações", ServerCog],
  ["/operacoes", "Operações", Activity],
  ["/relatorios", "Relatórios", FileText],
  ["/ajustes", "Configurações", Settings],
] as const;
function Marca() {
  return (
    <strong className="marca">
      <svg width="31" height="31" viewBox="0 0 32 32" fill="none" aria-hidden>
        <rect width="32" height="32" rx="8" fill="#08766f" />
        <path
          d="M6 9h3c6 0 8 14 14 14h3M21 19l5 4-5 4"
          stroke="white"
          strokeWidth="2.5"
        />
        <path
          d="M6 23h3c6 0 8-14 14-14h3M21 5l5 4-5 4"
          stroke="#8aefe0"
          strokeWidth="2.5"
        />
      </svg>
      MigrateX
    </strong>
  );
}
class Limite extends Component<{ children: ReactNode }> {
  state = { erro: false };
  static getDerivedStateFromError() {
    return { erro: true };
  }
  render() {
    return this.state.erro ? (
      <Alert severity="error">
        Não foi possível abrir esta página. Recarregue a aplicação.
      </Alert>
    ) : (
      this.props.children
    );
  }
}
function Ajustes({
  admin,
  preferencia,
  selecionar,
}: {
  admin: boolean;
  preferencia: Preferencia;
  selecionar: (p: Preferencia) => void;
}) {
  const q = consulta<string[][]>("audit", admin);
  return (
    <>
      <h1>Configurações</h1>
      <section>
        <h2>Aparência</h2>
        <TextField
          select
          sx={{ mt: 2, minWidth: 220 }}
          label="Tema"
          value={preferencia}
          onChange={(e) => selecionar(e.target.value as Preferencia)}
        >
          {(["claro", "escuro", "sistema"] as const).map((v) => (
            <MenuItem key={v} value={v}>
              {v === "sistema"
                ? "Seguir o sistema"
                : v === "claro"
                  ? "Claro"
                  : "Escuro"}
            </MenuItem>
          ))}
        </TextField>
      </section>
      {desktop && <Preferencias />}
      {desktop && <AjustesPostgres />}
      <section>
        <h2>Instalação local</h2>
        <p>
          Português do Brasil ·{" "}
          {Intl.DateTimeFormat().resolvedOptions().timeZone}
        </p>
        <p>PostgreSQL · pgx/v5 · SQLite local</p>
        <p>
          Os arquivos migratex.yaml e upgrade.yaml no servidor controlam os
          diretórios, prazos e políticas dos motores. Uma operação por vez.
        </p>
      </section>
      {admin && (
        <section>
          <h2>Auditoria administrativa</h2>
          {q.data?.map(([dia, acao, id], i) => (
            <div className="linha" key={i}>
              <code>{dia} UTC</code>
              {acao}
              <code>{id}</code>
            </div>
          ))}
          {q.error?.message}
        </section>
      )}
    </>
  );
}
function Console({
  preferencia,
  selecionar,
  admin,
  tema,
  escuro,
}: {
  admin: boolean;
  tema: () => void;
  escuro: boolean;
  preferencia: Preferencia;
  selecionar: (p: Preferencia) => void;
}) {
  const local = useLocation(),
    ir = useNavigate(),
    [menu, abrir] = useState(false),
    [busca, buscar] = useState(false),
    compacto = useMediaQuery("(max-width:1000px)");
  useEffect(() => {
    function tecla(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        if (!document.querySelector('[role="dialog"]')) buscar(true);
      }
    }
    window.addEventListener("keydown", tecla);
    return () => window.removeEventListener("keydown", tecla);
  }, []);
  const caminho = local.pathname + local.search;
  const [abertas, guardar] = useState<string[]>([]);
  const abas = desktop ? Array.from(new Set([...abertas, caminho])) : [caminho];
  useEffect(() => {
    if (desktop)
      guardar((lista) =>
        lista.includes(caminho) ? lista : [...lista, caminho],
      );
  }, [caminho]);
  const atual = itens.find(
    ([c]) => c === "/" + local.pathname.split("/")[1],
  )?.[1];
  return (
    <div className={desktop ? "console nativo" : "console"}>
      {desktop && <Barra />}
      <Drawer
        variant={compacto ? "temporary" : "permanent"}
        open={!compacto || menu}
        onClose={() => abrir(false)}
        sx={{ width: compacto ? 0 : 218 }}
        slotProps={{
          paper: {
            className: "lateral",
            sx: { bottom: desktop ? 30 : 0, height: "auto" },
          },
        }}
      >
        <Marca />
        <nav>
          {itens.map(([c, n, I], i) => (
            <div key={c}>
              {[0, 3, desktop ? 9 : 7].includes(i) && (
                <small>
                  {i === 0
                    ? "Ambiente"
                    : i === 3
                      ? "Banco de dados"
                      : "Monitoramento"}
                </small>
              )}
              <NavLink to={c} end={i === 0} onClick={() => abrir(false)}>
                <I size={17} />
                {n}
              </NavLink>
            </div>
          ))}
        </nav>
        <footer>
          <b>{admin ? "Administrador" : "Consulta"}</b>
          <span>Instalação local</span>
          {desktop ? (
            <IconButton
              aria-label="Fechar aplicativo"
              title="Fechar aplicativo"
              onClick={() => window.runtime.Quit()}
            >
              <LogOut size={17} />
            </IconButton>
          ) : (
            <IconButton
              aria-label="Encerrar sessão"
              title="Encerrar sessão"
              onClick={() => location.reload()}
            >
              <LogOut size={17} />
            </IconButton>
          )}
        </footer>
      </Drawer>
      <div className="conteudo">
        <AppBar
          position="static"
          sx={{ borderBottom: 1, borderColor: "divider" }}
        >
          <Toolbar variant="dense" sx={{ gap: 1.4, fontSize: 13 }}>
            {compacto && (
              <IconButton
                aria-label="Abrir navegação"
                onClick={() => abrir(true)}
              >
                <Menu size={18} />
              </IconButton>
            )}
            {!compacto && (
              <>
                <span>{desktop ? "MigrateX Desktop" : "Console"}</span>
                <ChevronRight size={15} />
              </>
            )}
            <b>{atual}</b>
            <Button
              variant="outlined"
              sx={{
                ml: "auto",
                borderColor: "divider",
                color: "text.secondary",
                gap: 1,
              }}
              onClick={() => buscar(true)}
              aria-label="Buscar página"
            >
              <Search size={16} />
              {!compacto && "Buscar"} <kbd>Ctrl K</kbd>
            </Button>
            <Tooltip title="Alternar tema">
              <IconButton
                aria-label="Alternar tema"
                title="Alternar tema"
                onClick={tema}
              >
                {escuro ? <Sun size={19} /> : <Moon size={19} />}
              </IconButton>
            </Tooltip>
          </Toolbar>
        </AppBar>
        {desktop && (
          <div className="abas">
            {abas.map((a) => (
              <div key={a} className={a === caminho ? "aberta" : ""}>
                <ButtonBase onClick={() => ir(a)}>
                  {
                    itens.find(
                      ([href]) => href === "/" + a.split("/")[1].split("?")[0],
                    )?.[1]
                  }{" "}
                  {a.startsWith("/operacoes/")
                    ? a.split("/")[2].slice(0, 6)
                    : a.includes("?")
                      ? a.split("=").at(-1)?.slice(0, 5)
                      : ""}
                </ButtonBase>
                {abas.length > 1 && (
                  <ButtonBase
                    aria-label={"Fechar " + a}
                    onClick={() => {
                      const restantes = abas.filter((x) => x !== a);
                      guardar(restantes);
                      if (caminho === a) ir(restantes.at(-1)!);
                    }}
                  >
                    ×
                  </ButtonBase>
                )}
              </div>
            ))}
          </div>
        )}
        {abas.map((aba) => (
          <PainelAtivo key={aba} mode={aba === caminho ? "visible" : "hidden"}>
            <main>
              <Limite>
                <Suspense fallback={<LinearProgress />}>
                  <Routes location={aba}>
                    {desktop && (
                      <Route
                        path="/backup-upgrade"
                        element={<Studio atualizacao />}
                      />
                    )}
                    {desktop && <Route path="/studio" element={<Studio />} />}
                    <Route path="/" element={<Inicio admin={admin} />} />
                    <Route
                      path="/conexoes"
                      element={<Conexoes admin={admin} />}
                    />
                    <Route
                      path="/explorar"
                      element={
                        admin ? (
                          <Explorar />
                        ) : (
                          <Alert severity="info">
                            O catálogo contém definições SQL e exige acesso
                            administrativo.
                          </Alert>
                        )
                      }
                    />
                    <Route
                      path="/migrations"
                      element={<Migracoes admin={admin} />}
                    />
                    {["comparar", "transferir"].map((c) => (
                      <Route
                        key={c}
                        path={"/" + c}
                        element={
                          <Dados
                            key={c}
                            admin={admin}
                            transferencia={c === "transferir"}
                          />
                        }
                      />
                    ))}
                    <Route
                      path="/upgrades"
                      element={<Upgrade admin={admin} />}
                    />
                    <Route path="/operacoes/:id?" element={<Operacoes />} />
                    <Route
                      path="/relatorios"
                      element={<Operacoes relatorio />}
                    />
                    <Route
                      path="/ajustes"
                      element={
                        <Ajustes
                          preferencia={preferencia}
                          selecionar={selecionar}
                          admin={admin}
                        />
                      }
                    />
                    <Route path="*" element={<p>Página não encontrada.</p>} />
                  </Routes>
                </Suspense>
              </Limite>
            </main>
          </PainelAtivo>
        ))}
      </div>
      {busca && (
        <Pesquisa admin={admin} itens={itens} fechar={() => buscar(false)} />
      )}
    </div>
  );
}
function App() {
  const [pronto, liberar] = useState(!desktop);
  useEffect(() => {
    if (desktop) {
      servicos()
        .Pronto()
        .then(liberar)
        .catch(() => falha("Erro ao inicializar o ambiente local."));
    }
  }, []);
  const [admin, entrar] = useState<boolean | undefined>(
      desktop ? true : undefined,
    ),
    [erro, falha] = useState(""),
    [espera, aguardar] = useState(false);
  const { escuro, estilo, selecionar, preferencia } = useTema();
  if (!pronto)
    return (
      <main aria-live="polite">
        {erro || "Abrindo o ambiente local…"}
        <LinearProgress />
      </main>
    );
  return (
    <ThemeProvider theme={estilo}>
      <CssBaseline />
      <div data-tema={escuro ? "escuro" : "claro"}>
        {admin === undefined ? (
          <div className="acesso">
            <div className="arte">
              <Marca />
              <svg viewBox="0 0 520 340" fill="none" aria-hidden>
                {[0, 1, 2, 3, 4, 5, 6, 7, 8].map((i) => (
                  <g key={i} transform={"translate(0 " + i * 8 + ")"}>
                    <path
                      d="M0 40H135C245 40 275 235 385 235H520"
                      stroke="#4fc6bd"
                    />
                    <path
                      d="M0 235H135C245 235 275 40 385 40H520"
                      stroke="#aaf5dd"
                    />
                    <circle
                      cx={i % 2 ? 80 : 442}
                      cy={i % 2 ? 235 : 40}
                      r="2.5"
                      fill="white"
                    />
                  </g>
                ))}
              </svg>
              <div>
                <small>POSTGRESQL</small>
                <h1>Console de operações</h1>
                <p>Estruturas, migrations e atualizações de bancos de dados.</p>
              </div>
            </div>
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                aguardar(true);
                autenticar(String(new FormData(e.currentTarget).get("token")));
                try {
                  entrar((await api<{ admin: boolean }>("session")).admin);
                } catch {
                  autenticar("");
                  falha("Verifique o token e a disponibilidade do servidor.");
                } finally {
                  aguardar(false);
                }
              }}
            >
              <Marca />
              <LockKeyhole size={24} />
              <h1>Acessar o console</h1>
              <p>Use o token de acesso da sua instalação local.</p>
              <CampoSenha
                name="token"
                required
                autoComplete="off"
                label="Token de acesso"
                placeholder="Cole seu token"
              />
              {erro && <Alert severity="error">{erro}</Alert>}
              <Button
                disabled={espera}
                variant="contained"
                fullWidth
                type="submit"
                endIcon={<ArrowRight size={16} />}
              >
                Entrar
              </Button>
            </form>
          </div>
        ) : (
          <Console
            admin={admin}
            preferencia={preferencia}
            selecionar={selecionar}
            tema={() => selecionar(escuro ? "claro" : "escuro")}
            escuro={escuro}
          />
        )}
      </div>
    </ThemeProvider>
  );
}
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={cliente}>
    <HashRouter>
      <App />
    </HashRouter>
  </QueryClientProvider>,
);
