"use strict";
const el=id=>document.getElementById(id);
let token="", atual="", monitor;
async function api(rota,dados,arquivo=false){
 const resposta=await fetch("/api/upgrades/"+rota,{method:dados?"POST":"GET",headers:{Authorization:"Bearer "+token,"Content-Type":"application/json"},body:dados?JSON.stringify(dados):undefined});
 if(!resposta.ok)throw Error(await resposta.text());
 return arquivo?resposta.blob():resposta.json();
}
function acao(id,funcao){
 const alvo=el(id);
 alvo[alvo.tagName==="FORM"?"onsubmit":"onclick"]=async evento=>{
 evento.preventDefault();el("mensagem").textContent="Processando…";alvo.disabled=true;
 try{await funcao();el("mensagem").textContent=""}catch(erro){el("mensagem").textContent=erro.message}finally{alvo.disabled=false}
 };
}
async function tarefa(rota,dados={}){
 const {ID}=await api(rota,dados);
 for(;;){
 const t=await api("jobs/"+ID);
 if(t.Operacao){await abrir(t.Operacao);return}
 if(t.Finalizada){if(t.Erro)throw Error(t.Erro);return t.Resultado}
 await new Promise(res=>setTimeout(res,750));
 }
}
function linha(texto,classe=""){
 const p=document.createElement("p");p.textContent=texto;p.className=classe;el("resumo").append(p)
}
function mostrar(valor){
 clearTimeout(monitor);
 atual=valor.ID||"";
 el("codigo").value=atual;
 if(atual)localStorage.setItem("ultimoMX",atual);
 el("resultado").hidden=false;
 el("preparar").hidden=true;el("confirmar").hidden=true;el("operacao").hidden=true;
 el("aceite").value="";el("parada").checked=el("parado").checked=false;
 el("dados").textContent=JSON.stringify(valor,null,2);el("resumo").replaceChildren();
 el("titulo").textContent=atual||valor.Alias||"Compatibilidade";
 if(valor.Plano){
 el("operacao").hidden=false;
 const ativa=!valor.Fim||valor.Fim.startsWith("0001");
 el("cancelar").hidden=!ativa;el("validar").hidden=ativa;
 linha(valor.Estado+" · "+valor.Atual);
 for(const x of valor.Eventos||[])linha(x.Resultado+" · "+x.Etapa+" · "+x.DuracaoMS+" ms");
 if(valor.Erro)linha(valor.Erro,"erro");
 for(const x of valor.Validacao||[])linha(x.Item+" · "+x.Resultado+" · "+x.Detalhe);
 if(ativa)monitor=setTimeout(()=>abrir(valor.ID).catch(e=>el("mensagem").textContent=e.message),1500);
 }else if(valor.Origem){
 linha(valor.Origem.Alias+" · "+valor.Origem.Versao+" → "+valor.Destino.Alias+" · "+valor.Destino.Versao+" / "+valor.Estrategia);
 linha(valor.Indisponibilidade);linha("Backup · "+valor.Backup);
 for(const risco of valor.Riscos)linha(risco,"alerta");
 for(const x of valor.Verificacoes)linha(x.Resultado+" · "+x.Item+" · "+x.Detalhe,x.Resultado==="Compatible"?"":x.Resultado==="Warning"?"alerta":"erro");
 linha(valor.Etapas.join(" → "));linha(valor.Recuperacao);
 el("preparar").hidden=!atual||valor.Verificacoes.some(x=>!["Compatible","Warning"].includes(x.Resultado));
 el("fisico").hidden=valor.Estrategia!=="physical";
 }else{linha(valor.Versao+" · "+valor.Codificacao+" · "+valor.Locale);linha(valor.Esquemas.join(", "))}
}
async function abrir(id){mostrar(await api((id.startsWith("UP-")?"plans/":"operations/")+encodeURIComponent(id)))}
acao("login",async()=>{
 token=el("token").value;
 const nomes=await api("profiles");el("token").value="";
 for(const id of ["origem","destino"])el(id).replaceChildren(...nomes.map(nome=>new Option(nome,nome)));
 el("destino").selectedIndex=Math.min(1,nomes.length-1);
 el("entrada").hidden=true;el("area").hidden=el("sair").hidden=false;
 el("codigo").value=localStorage.getItem("ultimoMX")||"";
});
el("sair").onclick=()=>location.reload();
acao("buscar",()=>abrir(el("codigo").value.trim()));
for(const [id,rota] of Object.entries({inspecionar:"inspect",analisar:"analyze",planejar:"plans"})){
 acao(id,async()=>mostrar(await tarefa(rota,{Origem:el("origem").value,Destino:el("destino").value,Estrategia:el("estrategia").value})));
}
acao("verificar",async()=>{const plano=await tarefa("plans/"+atual+"/check");mostrar(plano);el("confirmar").hidden=false});
acao("executar",async()=>{
 if(el("aceite").value!==atual||!el("parado").checked||(!el("fisico").hidden&&!el("parada").checked))throw Error("Confira o ID e as confirmações obrigatórias.");
 await tarefa("plans/"+atual+"/execute",{Confirmacao:{Plano:atual,EscritasSuspensas:true,Parada:el("parada").checked?atual:""}})
});
acao("cancelar",async()=>{if(confirm("Solicitar cancelamento? Pode ser necessário recuperar o ambiente."))await api("operations/"+atual+"/cancel",{})});
acao("validar",async()=>{const itens=await tarefa("operations/"+atual+"/validate");for(const v of itens)linha(v.Item+" · "+v.Resultado+" · "+v.Detalhe)});
for(const id of ["json","md"])acao(id,async()=>{
 const blob=await api("operations/"+atual+"/report?format="+(id==="md"?"markdown":"json"),null,true);
 const a=document.createElement("a");a.href=URL.createObjectURL(blob);a.download=atual+"."+id;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)
});
