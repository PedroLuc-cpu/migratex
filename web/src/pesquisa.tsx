import type { PopperProps } from "@mui/material";
function Resultados({ children, open }: PopperProps) {
  return open && typeof children !== "function" ? <div>{children}</div> : null;
}
import {
  Autocomplete,
  Dialog,
  DialogTitle,
  ListItemIcon,
  ListItemText,
  TextField,
} from "@mui/material";
import { Database, Activity, type LucideIcon } from "lucide-react";
import { useNavigate } from "react-router-dom";
import { conexoes, operacoes, nomes } from "./api";
export function Pesquisa({
  itens,
  fechar,
  admin,
}: {
  itens: ReadonlyArray<readonly [string, string, LucideIcon]>;
  fechar: () => void;
  admin: boolean;
}) {
  const ir = useNavigate(),
    c = conexoes(),
    o = operacoes();
  const opcoes = [
    ...itens.map(([rota, nome, Icone]) => ({
      rota,
      nome,
      Icone,
      grupo: "Páginas",
    })),
    ...(c.data || []).map((x) => ({
      nome: x.Nome + " · " + x.Banco,
      Icone: Database,
      grupo: "Conexões",
      rota: admin ? "/explorar?id=" + x.ID : "/conexoes?id=" + x.ID,
    })),
    ...(o.data || []).map((x) => ({
      nome: [nomes[x.Tipo] || x.Tipo, x.Origem, x.Destino, x.ID]
        .filter(Boolean)
        .join(" · "),
      Icone: Activity,
      grupo: "Operações",
      rota: "/operacoes/" + x.ID,
    })),
  ];
  return (
    <Dialog
      open
      onClose={fechar}
      sx={{ "& .MuiDialog-container": { alignItems: "flex-start", pt: "6vh" } }}
    >
      <DialogTitle>Buscar no MigrateX</DialogTitle>
      <Autocomplete
        open
        autoHighlight
        disablePortal
        forcePopupIcon={false}
        options={opcoes}
        getOptionLabel={(x) => x.nome}
        getOptionKey={(x) => x.rota}
        groupBy={(x) => x.grupo}
        noOptionsText="Nenhum resultado encontrado"
        onClose={(_, r) => {
          if (r === "escape") fechar();
        }}
        slots={{ popper: Resultados }}
        slotProps={{
          paper: { elevation: 0 },
          listbox: { sx: { maxHeight: "50vh" } },
        }}
        onChange={(_, v) => {
          if (v) {
            fechar();
            ir(v.rota);
          }
        }}
        renderInput={(params) => (
          <TextField
            {...params}
            autoFocus
            label="Página, conexão ou operação"
          />
        )}
        renderOption={({ key, ...props }, x, { inputValue }) => {
          const i = x.nome.toLowerCase().indexOf(inputValue.toLowerCase()),
            j = i + inputValue.length;
          return (
            <li key={key} {...props}>
              <ListItemIcon>
                <x.Icone size={17} />
              </ListItemIcon>
              <ListItemText sx={{ overflowWrap: "anywhere" }}>
                {!inputValue || i < 0 ? (
                  x.nome
                ) : (
                  <>
                    {x.nome.slice(0, i)}
                    <mark>{x.nome.slice(i, j)}</mark>
                    {x.nome.slice(j)}
                  </>
                )}
              </ListItemText>
            </li>
          );
        }}
        sx={{ px: 3, pb: 2, pt: 1, overflowY: "auto" }}
      />
    </Dialog>
  );
}
