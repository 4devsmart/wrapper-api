package nfe

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
	"github.com/4devsmart/wrapper-api/internal/platform/versao"
)

// modeloNFe é o único modelo deste contrato. A biblioteca assume 65 (NFC-e)
// quando o INI não diz, então ele vai sempre escrito.
const modeloNFe = 55

// versaoLeiaute é a versão do leiaute da NF-e.
const versaoLeiaute = "4.00"

// iniBuilder é o construtor do INI da NF-e. As chaves seguem a grafia do
// leitor da biblioteca (ACBrNFe.IniReader.pas), que nem sempre é a do XML:
// tpOP, Cilin, nSeqAdi, qBCprod, tpag.
type iniBuilder struct{ inifmt.Builder }

// ToINI traduz o pedido para o INI que a ACBrLibNFe carrega (NFE_CarregarINI).
//
// Seção que a biblioteca só lê se encontrar uma chave de presença (o vBC do
// II, o vBCUFDest da partilha, o CST dos tributos) recebe essa chave sempre,
// inclusive zerada: omitida, o grupo inteiro seria descartado em silêncio.
func ToINI(p PedidoEmissao) string {
	inf := p.InfNFe
	var b iniBuilder
	b.NaUF(inf.Emit.EnderEmit.UF)

	b.Secao("infNFe")
	b.KV("versao", versaoLeiaute)
	b.ide(inf.Ide, p.Ambiente)
	b.emitente(inf.Emit)
	b.destinatario(inf.Dest)
	b.local("Retirada", inf.Retirada)
	b.local("Entrega", inf.Entrega)
	for i, a := range inf.AutXML {
		b.Secao("autXML" + inifmt.Seq3(i+1))
		b.cnpjOuCPF(a.CNPJ, a.CPF)
	}
	for i, d := range inf.Det {
		b.det(i+1, d)
	}
	b.total(inf.Total)
	b.transp(inf.Transp)
	b.cobr(inf.Cobr)
	b.pag(inf.Pag)
	if m := inf.InfIntermed; m != nil {
		b.Secao("infIntermed")
		b.KV("CNPJ", m.CNPJ)
		b.KV("idCadIntTran", m.IDCadIntTran)
	}
	b.infAdic(inf.InfAdic)
	if e := inf.Exporta; e != nil {
		b.Secao("exporta")
		b.KV("UFSaidaPais", e.UFSaidaPais)
		b.KV("xLocExporta", e.XLocExporta)
		b.KVOpt("xLocDespacho", e.XLocDespacho)
	}
	if c := inf.Compra; c != nil {
		b.Secao("compra")
		b.KVOpt("xNEmp", c.XNEmp)
		b.KVOpt("xPed", c.XPed)
		b.KVOpt("xCont", c.XCont)
	}
	if r := inf.InfRespTec; r != nil {
		b.Secao("infRespTec")
		b.KV("CNPJ", r.CNPJ)
		b.KV("xContato", r.XContato)
		b.KV("email", r.Email)
		b.KV("fone", r.Fone)
	}
	return b.String()
}

// --- formatação ---------------------------------------------------------------

// decimal escreve o número inteiro, sem arredondar, com vírgula decimal. A
// biblioteca aceita vírgula ou ponto (StringToFloat troca os dois pelo
// separador local), e a vírgula é o que os outros documentos já usam.
func decimal(v float64) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', -1, 64), ".", ",", 1)
}

// Dec escreve o decimal sempre, inclusive zero.
func (b *iniBuilder) Dec(chave string, v float64) { b.KV(chave, decimal(v)) }

// DecOpt omite o zero. O leitor da biblioteca usa zero como padrão de todo
// decimal, então omitir e escrever zero chegam ao mesmo XML.
func (b *iniBuilder) DecOpt(chave string, v float64) {
	if v != 0 {
		b.Dec(chave, v)
	}
}

// IntPtr escreve o inteiro quando informado, inclusive zero.
func (b *iniBuilder) IntPtr(chave string, v *int) {
	if v != nil {
		b.KVInt(chave, *v)
	}
}

// DataOpt escreve a data (sem hora) no fuso do emitente, ou nada.
func (b *iniBuilder) DataOpt(chave, s string) { b.KVOpt(chave, b.Data(s)) }

// cnpjOuCPF escreve quem estiver informado, com a chave do próprio documento:
// o leitor da biblioteca aceita CNPJ e CPF nas mesmas seções.
func (b *iniBuilder) cnpjOuCPF(cnpj, cpf string) {
	if cnpj != "" {
		b.KV("CNPJ", cnpj)
		return
	}
	b.KVOpt("CPF", cpf)
}

// competencia converte AAAA-MM no primeiro dia do mês, que é como a
// biblioteca guarda a competência (um TDateTime) e a devolve no XML.
func competencia(s string) string {
	if len(s) == 7 && s[4] == '-' {
		return "01/" + s[5:] + "/" + s[:4]
	}
	return s
}

// --- cabeçalho ----------------------------------------------------------------

func (b *iniBuilder) ide(ide Ide, ambiente string) {
	b.Secao("Identificacao")
	b.KVIntOpt("cNF", ide.CNF)
	b.KV("natOp", ide.NatOp)
	b.KVInt("mod", modeloNFe)
	b.KVInt("Serie", ide.Serie)
	b.KVInt("nNF", ide.NNF)
	b.KV("dhEmi", b.DataHora(ide.DhEmi))
	b.KVOpt("dhSaiEnt", b.DataHoraOpt(ide.DhSaiEnt))
	b.DataOpt("dPrevEntrega", ide.DPrevEntrega)
	b.IntPtr("tpNF", ide.TpNF)
	b.KVIntOpt("idDest", ide.IDDest)
	b.KVOpt("cMunFG", ide.CMunFG)
	b.KVOpt("cMunFGIBS", ide.CMunFGIBS)
	b.IntPtr("tpImp", ide.TpImp)
	b.KVIntOpt("tpEmis", ide.TpEmis)
	b.KV("tpAmb", fiscal.TpAmb(ambiente))
	b.KVIntOpt("finNFe", ide.FinNFe)
	b.KVOpt("tpNFDebito", ide.TpNFDebito)
	b.KVOpt("tpNFCredito", ide.TpNFCredito)
	b.KVInt("indFinal", ide.IndFinal)
	b.KVInt("indPres", ide.IndPres)
	b.IntPtr("indIntermed", ide.IndIntermed)
	b.KVOpt("cIndOp", ide.CIndOp)
	b.KVInt("procEmi", ide.ProcEmi)
	b.KV("verProc", cmp.Or(ide.VerProc, versao.Emissor()))
	b.KVOpt("dhCont", b.DataHoraOpt(ide.DhCont))
	b.KVOpt("xJust", ide.XJust)

	for i, r := range ide.NFref {
		b.nfRef(i+1, r)
	}
	if g := ide.GCompraGov; g != nil {
		b.Secao("gCompraGov")
		b.KVInt("tpEnteGov", g.TpEnteGov)
		b.Dec("pRedutor", g.PRedutor)
		b.KVInt("tpOperGov", g.TpOperGov)
		for i, ch := range g.RefDFeAnt {
			b.Secao("refDFeAnt" + inifmt.Seq3(i+1))
			b.KV("refDFeAnt", ch)
		}
	}
	if g := ide.GPagAntecipado; g != nil {
		// Duas casas no índice: é como Ler_gPagAntecipado monta a seção.
		for i, ch := range g.RefNFe {
			b.Secao("gPagAntecipado" + inifmt.Seq2(i+1))
			b.KV("refNFe", ch)
		}
	}
}

// nfRef escreve um documento referenciado com o Tipo explícito: sem ele a
// biblioteca adivinha pelo campo preenchido, e a adivinhação toma uma NF de
// produtor com IE por NF modelo 1.
func (b *iniBuilder) nfRef(i int, r NFref) {
	b.Secao("NFref" + inifmt.Seq3(i))
	switch {
	case r.RefNFe != "" || r.RefNFeSig != "":
		b.KV("Tipo", "NFe")
		b.KVOpt("refNFe", r.RefNFe)
		b.KVOpt("refNFeSig", r.RefNFeSig)
	case r.RefNF != nil:
		n := r.RefNF
		b.KV("Tipo", "NF")
		b.KVInt("cUF", n.CUF)
		b.KV("AAMM", n.AAMM)
		b.KV("CNPJ", n.CNPJ)
		b.KV("mod", n.Mod)
		b.KVInt("Serie", n.Serie)
		b.KVInt("nNF", n.NNF)
	case r.RefNFP != nil:
		n := r.RefNFP
		b.KV("Tipo", "NFP")
		b.KVInt("cUF", n.CUF)
		b.KV("AAMM", n.AAMM)
		b.cnpjOuCPF(n.CNPJ, n.CPF)
		b.KV("IE", n.IE)
		b.KV("mod", n.Mod)
		b.KVInt("Serie", n.Serie)
		b.KVInt("nNF", n.NNF)
	case r.RefCTe != "":
		b.KV("Tipo", "CTe")
		b.KV("refCTe", r.RefCTe)
	case r.RefECF != nil:
		b.KV("Tipo", "ECF")
		b.KV("mod", r.RefECF.Mod)
		b.KV("nECF", r.RefECF.NECF)
		b.KV("nCOO", r.RefECF.NCOO)
	}
}

func (b *iniBuilder) emitente(e Emitente) {
	b.Secao("Emitente")
	b.cnpjOuCPF(e.CNPJ, e.CPF)
	b.KV("xNome", e.XNome)
	b.KVOpt("xFant", e.XFant)
	b.KVOpt("IE", e.IE)
	b.KVOpt("IEST", e.IEST)
	b.KVOpt("IM", e.IM)
	b.KVOpt("CNAE", e.CNAE)
	b.KVIntOpt("CRT", e.CRT)
	b.KVOpt("ISUFEmit", e.ISUFEmit)
	b.endereco(e.EnderEmit)
}

func (b *iniBuilder) endereco(e Endereco) {
	b.KV("xLgr", e.XLgr)
	b.KV("nro", e.Nro)
	b.KVOpt("xCpl", e.XCpl)
	b.KV("xBairro", e.XBairro)
	b.KV("cMun", e.CMun)
	b.KV("xMun", e.XMun)
	b.KV("UF", e.UF)
	b.KVOpt("CEP", e.CEP)
	b.KVIntOpt("cPais", e.CPais)
	b.KVOpt("xPais", e.XPais)
	b.KVOpt("Fone", e.Fone)
}

func (b *iniBuilder) destinatario(d *Destinatario) {
	if d == nil {
		return
	}
	b.Secao("Destinatario")
	switch {
	case d.CNPJ != "":
		b.KV("CNPJ", d.CNPJ)
	case d.CPF != "":
		b.KV("CPF", d.CPF)
	default:
		b.KVOpt("idEstrangeiro", d.IDEstrangeiro)
	}
	b.KVOpt("xNome", d.XNome)
	b.KVIntOpt("indIEDest", d.IndIEDest)
	b.KVOpt("IE", d.IE)
	b.KVOpt("ISUF", d.ISUF)
	b.KVOpt("IM", d.IM)
	b.KVOpt("Email", d.Email)
	if d.EnderDest != nil {
		b.endereco(*d.EnderDest)
	}
}

func (b *iniBuilder) local(secao string, l *Local) {
	if l == nil {
		return
	}
	b.Secao(secao)
	b.cnpjOuCPF(l.CNPJ, l.CPF)
	b.KVOpt("xNome", l.XNome)
	b.KV("xLgr", l.XLgr)
	b.KV("nro", l.Nro)
	b.KVOpt("xCpl", l.XCpl)
	b.KV("xBairro", l.XBairro)
	b.KV("cMun", l.CMun)
	b.KV("xMun", l.XMun)
	b.KV("UF", l.UF)
	b.KVOpt("CEP", l.CEP)
	b.KVIntOpt("cPais", l.CPais)
	b.KVOpt("xPais", l.XPais)
	b.KVOpt("Fone", l.Fone)
	b.KVOpt("Email", l.Email)
	b.KVOpt("IE", l.IE)
}

// --- itens ----------------------------------------------------------------

func (b *iniBuilder) det(i int, d Det) {
	n := inifmt.Seq3(i)
	p := d.Prod
	b.produto(n, d)
	b.rastreio(n, p)
	for j, di := range p.DI {
		b.di(n, j+1, di)
	}
	b.exportacao(n, p.DetExport)
	if dv := d.ImpostoDevol; dv != nil {
		b.Secao("impostoDevol" + n)
		b.Dec("pDevol", dv.PDevol)
		b.Dec("vIPIDevol", dv.IPI.VIPIDevol)
	}
	b.especificos(n, p)
	b.imposto(n, d.Imposto)
	if o := d.ObsItem; o != nil {
		b.obs("obsContItem"+n, o.ObsCont)
		b.obs("obsFiscoItem"+n, o.ObsFisco)
	}
	if r := d.DFeReferenciado; r != nil {
		b.Secao("DFeReferenciado" + n)
		b.KV("chaveAcesso", r.ChaveAcesso)
		b.KVIntOpt("nItem", r.NItem)
	}
}

// produto escreve [Produtonnn]. O vTotTrib, o vItem e o infAdProd são do
// item, não do produto, mas a biblioteca os lê nesta seção.
func (b *iniBuilder) produto(n string, d Det) {
	p := d.Prod
	b.Secao("Produto" + n)
	b.KV("cProd", p.CProd)
	b.KVOpt("cEAN", p.CEAN)
	b.KVOpt("cBarra", p.CBarra)
	b.KV("xProd", p.XProd)
	b.KV("NCM", p.NCM)
	b.KVOpt("CEST", p.CEST)
	b.KVOpt("indEscala", p.IndEscala)
	b.KVOpt("CNPJFab", p.CNPJFab)
	b.KVOpt("cBenef", p.CBenef)
	b.KVOpt("tpCredPresIBSZFM", p.TpCredPresIBSZFM)
	b.KVOpt("EXTIPI", p.EXTIPI)
	b.KV("CFOP", p.CFOP)
	b.KV("uCom", p.UCom)
	b.Dec("qCom", p.QCom)
	b.Dec("vUnCom", p.VUnCom)
	b.Dec("vProd", p.VProd)
	b.KVOpt("cEANTrib", p.CEANTrib)
	b.KVOpt("cBarraTrib", p.CBarraTrib)
	b.KVOpt("uTrib", p.UTrib)
	b.DecOpt("qTrib", p.QTrib)
	b.DecOpt("vUnTrib", p.VUnTrib)
	b.DecOpt("vFrete", p.VFrete)
	b.DecOpt("vSeg", p.VSeg)
	b.DecOpt("vDesc", p.VDesc)
	b.DecOpt("vOutro", p.VOutro)
	b.IntPtr("indTot", p.IndTot)
	b.KVOpt("xPed", p.XPed)
	b.KVOpt("nItemPed", p.NItemPed)
	b.KVOpt("nFCI", p.NFCI)
	b.KVOpt("nRECOPI", p.NRECOPI)
	b.DecOpt("vTotTrib", d.Imposto.VTotTrib)
	b.IntPtr("indBemMovelUsado", p.IndBemMovelUsado)
	b.DecOpt("vItem", d.VItem)
	b.KVOpt("infAdProd", d.InfAdProd)
}

// rastreio escreve o crédito presumido, a NVE e os lotes do produto.
func (b *iniBuilder) rastreio(n string, p Prod) {
	// O índice do crédito presumido tem UMA casa: Ler_ProdutogCred monta
	// 'gCred' + item(3) + j(1).
	for j, g := range p.GCred {
		b.Secao("gCred" + n + strconv.Itoa(j+1))
		b.KV("cCredPresumido", g.CCredPresumido)
		b.Dec("pCredPresumido", g.PCredPresumido)
		b.Dec("vCredPresumido", g.VCredPresumido)
	}
	for j, nve := range p.NVE {
		b.Secao("NVE" + n + inifmt.Seq3(j+1))
		b.KV("NVE", nve)
	}
	for j, r := range p.Rastro {
		b.Secao("rastro" + n + inifmt.Seq3(j+1))
		b.KV("nLote", r.NLote)
		b.Dec("qLote", r.QLote)
		b.DataOpt("dFab", r.DFab)
		b.DataOpt("dVal", r.DVal)
		b.KVOpt("cAgreg", r.CAgreg)
	}
}

func (b *iniBuilder) exportacao(n string, ds []DetExport) {
	for j, e := range ds {
		b.Secao("detExport" + n + inifmt.Seq3(j+1))
		b.KVOpt("nDraw", e.NDraw)
		if x := e.ExportInd; x != nil {
			b.KV("nRE", x.NRE)
			b.KV("chNFe", x.ChNFe)
			b.Dec("qExport", x.QExport)
		}
	}
}

// especificos escreve os grupos de produto específico: veículo, medicamento,
// arma e combustível.
func (b *iniBuilder) especificos(n string, p Prod) {
	b.veiculo(n, p.VeicProd)
	if m := p.Med; m != nil {
		b.Secao("Medicamento" + n + inifmt.Seq3(1))
		b.KV("cProdANVISA", m.CProdANVISA)
		b.KVOpt("xMotivoIsencao", m.XMotivoIsencao)
		b.Dec("vPMC", m.VPMC)
	}
	for j, a := range p.Arma {
		b.Secao("Arma" + n + inifmt.Seq3(j+1))
		b.KVInt("tpArma", a.TpArma)
		b.KV("nSerie", a.NSerie)
		b.KV("nCano", a.NCano)
		b.KV("descr", a.Descr)
	}
	b.combustivel(n, p.Comb)
}

func (b *iniBuilder) di(n string, j int, di DI) {
	nd := n + inifmt.Seq3(j)
	b.Secao("DI" + nd)
	b.KV("nDi", di.NDI)
	b.DataOpt("dDi", di.DDI)
	b.KV("xLocDesemb", di.XLocDesemb)
	b.KV("UFDesemb", di.UFDesemb)
	b.DataOpt("dDesemb", di.DDesemb)
	b.KVIntOpt("tpViaTransp", di.TpViaTransp)
	b.DecOpt("vAFRMM", di.VAFRMM)
	b.KVIntOpt("tpIntermedio", di.TpIntermedio)
	b.KVOpt("CNPJ", di.CNPJ)
	b.KVOpt("UFTerceiro", di.UFTerceiro)
	b.KV("cExportador", di.CExportador)
	// O nAdicao é a chave de presença da adição (a biblioteca para de ler
	// na primeira sem ele) e vai sempre escrito.
	for k, a := range di.Adi {
		b.Secao("adi" + nd + inifmt.Seq3(k+1))
		b.KVInt("nAdicao", a.NAdicao)
		b.KVInt("nSeqAdi", a.NSeqAdic)
		b.KV("cFabricante", a.CFabricante)
		b.DecOpt("vDescDI", a.VDescDI)
		b.KVOpt("nDraw", a.NDraw)
	}
}

func (b *iniBuilder) veiculo(n string, v *VeicProd) {
	if v == nil {
		return
	}
	b.Secao("Veiculo" + n)
	b.KVInt("tpOP", v.TpOp)
	b.KV("Chassi", v.Chassi)
	b.KV("cCor", v.CCor)
	b.KV("xCor", v.XCor)
	b.KV("pot", v.Pot)
	b.KV("Cilin", v.Cilin)
	b.KV("pesoL", v.PesoL)
	b.KV("pesoB", v.PesoB)
	b.KV("nSerie", v.NSerie)
	b.KV("tpComb", v.TpComb)
	b.KV("nMotor", v.NMotor)
	b.KV("CMT", v.CMT)
	b.KV("dist", v.Dist)
	b.KVInt("anoMod", v.AnoMod)
	b.KVInt("anoFab", v.AnoFab)
	b.KV("tpPint", v.TpPint)
	b.KVInt("tpVeic", v.TpVeic)
	b.KVInt("espVeic", v.EspVeic)
	b.KV("VIN", v.VIN)
	b.KVIntOpt("condVeic", v.CondVeic)
	b.KV("cMod", v.CMod)
	b.KV("cCorDENATRAN", v.CCorDENATRAN)
	b.KVInt("lota", v.Lota)
	b.KVInt("tpRest", v.TpRest)
}

func (b *iniBuilder) combustivel(n string, c *Comb) {
	if c == nil {
		return
	}
	b.Secao("Combustivel" + n)
	b.KV("cProdANP", c.CProdANP)
	b.KV("descANP", c.DescANP)
	b.DecOpt("pGLP", c.PGLP)
	b.DecOpt("pGNn", c.PGNn)
	b.DecOpt("pGNi", c.PGNi)
	b.DecOpt("vPart", c.VPart)
	b.KVOpt("CODIF", c.CODIF)
	b.DecOpt("qTemp", c.QTemp)
	b.KV("UFCons", c.UFCons)
	b.DecOpt("pBio", c.PBio)
	if x := c.CIDE; x != nil {
		b.Secao("CIDE" + n)
		b.Dec("qBCprod", x.QBCProd)
		b.Dec("vAliqProd", x.VAliqProd)
		b.Dec("vCIDE", x.VCIDE)
	}
	if e := c.Encerrante; e != nil {
		b.Secao("encerrante" + n)
		b.KVInt("nBico", e.NBico)
		b.KVIntOpt("nBomba", e.NBomba)
		b.KVInt("nTanque", e.NTanque)
		b.Dec("vEncIni", e.VEncIni)
		b.Dec("vEncFin", e.VEncFin)
	}
	// Duas casas no índice da origem: 'origComb' + item(3) + j(2).
	for j, o := range c.OrigComb {
		b.Secao("origComb" + n + inifmt.Seq2(j+1))
		b.KV("cUFOrig", o.CUFOrig)
		b.KVInt("indImport", o.IndImport)
		b.Dec("pOrig", o.POrig)
	}
}

func (b *iniBuilder) obs(secao string, o *Obs) {
	if o == nil {
		return
	}
	b.Secao(secao)
	b.KV("xCampo", o.XCampo)
	b.KV("xTexto", o.XTexto)
}

// --- tributos do item ---------------------------------------------------------

func (b *iniBuilder) imposto(n string, im Imposto) {
	if im.ICMS != nil {
		b.icms(n, *im.ICMS)
	}
	b.icmsUFDest(n, im.ICMSUFDest)
	b.ipi(n, im.IPI)
	if ii := im.II; ii != nil {
		b.Secao("II" + n)
		b.Decs([]campo{{"vBC", ii.VBC}, {"vDespAdu", ii.VDespAdu}, {"vII", ii.VII}, {"vIOF", ii.VIOF}})
	}
	if im.PIS != nil {
		b.pisCofins("PIS"+n, "pPIS", "vPIS", im.PIS.escolhido())
	}
	if st := im.PISST; st != nil {
		b.pisCofinsST("PISST"+n, "pPis", "vPIS", pisCofinsGrupo{
			VBC: st.VBC, Aliq: st.PPIS, QBCProd: st.QBCProd, VAliqProd: st.VAliqProd, Valor: st.VPIS,
		})
		b.IntPtr("indSomaPISST", st.IndSomaPISST)
	}
	if im.COFINS != nil {
		b.pisCofins("COFINS"+n, "pCOFINS", "vCOFINS", im.COFINS.escolhido())
	}
	if st := im.COFINSST; st != nil {
		b.pisCofinsST("COFINSST"+n, "pCOFINS", "vCOFINS", pisCofinsGrupo{
			VBC: st.VBC, Aliq: st.PCOFINS, QBCProd: st.QBCProd, VAliqProd: st.VAliqProd, Valor: st.VCOFINS,
		})
		b.IntPtr("indSomaCOFINSST", st.IndSomaCOFINSST)
	}
	b.impostoSeletivo(n, im.IS)
	b.ibscbs(n, im.IBSCBS)
}

func (b *iniBuilder) icmsUFDest(n string, u *ICMSUFDest) {
	if u == nil {
		return
	}
	b.Secao("ICMSUFDest" + n)
	// vBCUFDest é a chave de presença da partilha.
	b.Decs([]campo{
		{"vBCUFDest", u.VBCUFDest},
		{"pICMSUFDest", u.PICMSUFDest},
		{"pICMSInter", u.PICMSInter},
		{"pICMSInterPart", u.PICMSInterPart},
		{"vICMSUFDest", u.VICMSUFDest},
		{"vICMSUFRemet", u.VICMSUFRemet},
	})
	b.DecsOpt([]campo{
		{"vBCFCPUFDest", u.VBCFCPUFDest},
		{"pFCPUFDest", u.PFCPUFDest},
		{"vFCPUFDest", u.VFCPUFDest},
	})
}

func (b *iniBuilder) impostoSeletivo(n string, s *IS) {
	if s == nil {
		return
	}
	b.Secao("IS" + n)
	b.KV("CSTIS", s.CSTIS)
	b.KV("cClassTribIS", s.CClassTribIS)
	b.KVOpt("uTrib", s.UTrib)
	b.DecsOpt([]campo{
		{"vBCIS", s.VBCIS},
		{"pIS", s.PIS},
		{"adRemIS", s.AdRemIS},
		{"qTrib", s.QTrib},
	})
	b.Dec("vIS", s.VIS)
}

// campo é um par chave-valor decimal de uma tabela: os grupos achatados têm
// dezenas de campos, e uma linha de código por campo só esconderia a ordem.
type campo struct {
	chave string
	valor float64
}

// DecsOpt escreve a tabela, omitindo os zeros.
func (b *iniBuilder) DecsOpt(cs []campo) {
	for _, c := range cs {
		b.DecOpt(c.chave, c.valor)
	}
}

// Decs escreve a tabela inteira, inclusive os zeros.
func (b *iniBuilder) Decs(cs []campo) {
	for _, c := range cs {
		b.Dec(c.chave, c.valor)
	}
}

func (b *iniBuilder) icms(n string, icms ICMS) {
	g, _ := icms.escolhido()
	b.Secao("ICMS" + n)
	b.KVInt("orig", g.Orig)
	b.KVOpt("CST", g.CST)
	b.KVOpt("CSOSN", g.CSOSN)
	b.KVIntOpt("modBC", g.ModBC)
	b.KVIntOpt("modBCST", g.ModBCST)
	b.KVOpt("cBenefRBC", g.CBenefRBC)
	b.KVOpt("UFST", g.UFST)
	b.KVIntOpt("motDesICMS", g.MotDesICMS)
	b.KVIntOpt("motDesICMSST", g.MotDesICMSST)
	b.KVIntOpt("motRedAdRem", g.MotRedAdRem)
	b.IntPtr("indDeduzDeson", g.IndDeduzDeson)
	b.DecsOpt([]campo{
		{"pRedBC", g.PRedBC},
		{"vBC", g.VBC},
		{"pICMS", g.PICMS},
		{"vICMS", g.VICMS},
		{"vBCFCP", g.VBCFCP},
		{"pFCP", g.PFCP},
		{"vFCP", g.VFCP},
		{"pMVAST", g.PMVAST},
		{"pRedBCST", g.PRedBCST},
		{"vBCST", g.VBCST},
		{"pICMSST", g.PICMSST},
		{"vICMSST", g.VICMSST},
		{"vBCFCPST", g.VBCFCPST},
		{"pFCPST", g.PFCPST},
		{"vFCPST", g.VFCPST},
		{"pBCOp", g.PBCOp},
		{"vBCSTRet", g.VBCSTRet},
		{"pST", g.PST},
		{"vICMSSTRet", g.VICMSSTRet},
		{"vBCFCPSTRet", g.VBCFCPSTRet},
		{"pFCPSTRet", g.PFCPSTRet},
		{"vFCPSTRet", g.VFCPSTRet},
		{"pCredSN", g.PCredSN},
		{"vCredICMSSN", g.VCredICMSSN},
		{"vBCSTDest", g.VBCSTDest},
		{"vICMSSTDest", g.VICMSSTDest},
		{"vICMSDeson", g.VICMSDeson},
		{"vICMSOp", g.VICMSOp},
		{"pDif", g.PDif},
		{"vICMSDif", g.VICMSDif},
		{"pRedBCEfet", g.PRedBCEfet},
		{"vBCEfet", g.VBCEfet},
		{"pICMSEfet", g.PICMSEfet},
		{"vICMSEfet", g.VICMSEfet},
		{"vICMSSubstituto", g.VICMSSubstituto},
		{"vICMSSTDeson", g.VICMSSTDeson},
		{"pFCPDif", g.PFCPDif},
		{"vFCPDif", g.VFCPDif},
		{"vFCPEfet", g.VFCPEfet},
		{"adRemICMS", g.AdRemICMS},
		{"vICMSMono", g.VICMSMono},
		{"adRemICMSReten", g.AdRemICMSReten},
		{"vICMSMonoReten", g.VICMSMonoReten},
		{"vICMSMonoDif", g.VICMSMonoDif},
		{"adRemICMSRet", g.AdRemICMSRet},
		{"vICMSMonoRet", g.VICMSMonoRet},
		{"qBCMono", g.QBCMono},
		{"qBCMonoReten", g.QBCMonoReten},
		{"pRedAdRem", g.PRedAdRem},
		{"qBCMonoRet", g.QBCMonoRet},
		{"vICMSMonoOp", g.VICMSMonoOp},
	})
}

func (b *iniBuilder) ipi(n string, ipi *IPI) {
	if ipi == nil {
		return
	}
	b.Secao("IPI" + n)
	b.KVOpt("CNPJProd", ipi.CNPJProd)
	b.KVOpt("cSelo", ipi.CSelo)
	b.KVIntOpt("qSelo", ipi.QSelo)
	b.KV("cEnq", ipi.CEnq)
	switch {
	case ipi.IPITrib != nil:
		t := ipi.IPITrib
		b.KV("CST", t.CST)
		b.DecOpt("vBC", t.VBC)
		b.DecOpt("pIPI", t.PIPI)
		b.DecOpt("qUnid", t.QUnid)
		b.DecOpt("vUnid", t.VUnid)
		b.Dec("vIPI", t.VIPI)
	case ipi.IPINT != nil:
		b.KV("CST", ipi.IPINT.CST)
	}
}

// pisCofinsGrupo é a forma achatada que [PISnnn] e [COFINSnnn] recebem: a
// biblioteca escolhe o grupo do XML pelo CST.
type pisCofinsGrupo struct {
	CST       string
	VBC       float64
	Aliq      float64
	QBCProd   float64
	VAliqProd float64
	Valor     float64
}

func (p PIS) escolhido() pisCofinsGrupo {
	switch {
	case p.PISAliq != nil:
		return pisCofinsGrupo{CST: p.PISAliq.CST, VBC: p.PISAliq.VBC, Aliq: p.PISAliq.PPIS, Valor: p.PISAliq.VPIS}
	case p.PISQtde != nil:
		return pisCofinsGrupo{
			CST: p.PISQtde.CST, QBCProd: p.PISQtde.QBCProd,
			VAliqProd: p.PISQtde.VAliqProd, Valor: p.PISQtde.VPIS,
		}
	case p.PISNT != nil:
		return pisCofinsGrupo{CST: p.PISNT.CST}
	case p.PISOutr != nil:
		o := p.PISOutr
		return pisCofinsGrupo{
			CST: o.CST, VBC: o.VBC, Aliq: o.PPIS,
			QBCProd: o.QBCProd, VAliqProd: o.VAliqProd, Valor: o.VPIS,
		}
	}
	return pisCofinsGrupo{}
}

func (c COFINS) escolhido() pisCofinsGrupo {
	switch {
	case c.COFINSAliq != nil:
		a := c.COFINSAliq
		return pisCofinsGrupo{CST: a.CST, VBC: a.VBC, Aliq: a.PCOFINS, Valor: a.VCOFINS}
	case c.COFINSQtde != nil:
		q := c.COFINSQtde
		return pisCofinsGrupo{CST: q.CST, QBCProd: q.QBCProd, VAliqProd: q.VAliqProd, Valor: q.VCOFINS}
	case c.COFINSNT != nil:
		return pisCofinsGrupo{CST: c.COFINSNT.CST}
	case c.COFINSOutr != nil:
		o := c.COFINSOutr
		return pisCofinsGrupo{
			CST: o.CST, VBC: o.VBC, Aliq: o.PCOFINS,
			QBCProd: o.QBCProd, VAliqProd: o.VAliqProd, Valor: o.VCOFINS,
		}
	}
	return pisCofinsGrupo{}
}

// pisCofinsST escreve [PISSTnnn] ou [COFINSSTnnn]. O vBC vai sempre: é a
// chave de presença do grupo, junto com o qBCProd.
func (b *iniBuilder) pisCofinsST(secao, chaveAliq, chaveValor string, g pisCofinsGrupo) {
	b.Secao(secao)
	b.Dec("vBC", g.VBC)
	b.DecOpt(chaveAliq, g.Aliq)
	b.DecOpt("qBCProd", g.QBCProd)
	b.DecOpt("vAliqProd", g.VAliqProd)
	b.Dec(chaveValor, g.Valor)
}

func (b *iniBuilder) pisCofins(secao, chaveAliq, chaveValor string, g pisCofinsGrupo) {
	b.Secao(secao)
	b.KV("CST", g.CST)
	b.DecOpt("vBC", g.VBC)
	b.DecOpt(chaveAliq, g.Aliq)
	b.DecOpt("qBCProd", g.QBCProd)
	b.DecOpt("vAliqProd", g.VAliqProd)
	b.DecOpt(chaveValor, g.Valor)
}

// ibscbs escreve o IBS e a CBS do item. Cada subgrupo é uma seção própria com
// o índice do item, e a biblioteca só lê os subgrupos se a seção do grupo
// acima existir: por isso a primeira chave de cada um vai sempre escrita.
func (b *iniBuilder) ibscbs(n string, t *IBSCBS) {
	if t == nil {
		return
	}
	b.Secao("IBSCBS" + n)
	b.KV("CST", t.CST)
	b.KV("cClassTrib", t.CClassTrib)
	b.IntPtr("indDoacao", t.IndDoacao)

	b.gIBSCBS(n, t.GIBSCBS)
	b.mono(n, t.GIBSCBSMono)
	if x := t.GTransfCred; x != nil {
		b.Secao("gTransfCred" + n)
		b.Dec("vIBS", x.VIBS)
		b.Dec("vCBS", x.VCBS)
	}
	if x := t.GAjusteCompet; x != nil {
		b.Secao("gAjusteCompet" + n)
		b.KV("competApur", competencia(x.CompetApur))
		b.Dec("vIBS", x.VIBS)
		b.Dec("vCBS", x.VCBS)
	}
	if x := t.GEstornoCred; x != nil {
		b.Secao("gEstornoCred" + n)
		b.Dec("vIBSEstCred", x.VIBSEstCred)
		b.Dec("vCBSEstCred", x.VCBSEstCred)
	}
	if x := t.GCredPresOper; x != nil {
		b.Secao("gCredPresOper" + n)
		b.Dec("vBCCredPres", x.VBCCredPres)
		b.KV("cCredPres", x.CCredPres)
		b.credPres("gIBSCredPres"+n, x.GIBSCredPres)
		b.credPres("gCBSCredPres"+n, x.GCBSCredPres)
	}
	if x := t.GCredPresIBSZFM; x != nil {
		b.Secao("gCredPresIBSZFM" + n)
		b.KV("competApur", competencia(x.CompetApur))
		b.KV("tpCredPresIBSZFM", x.TpCredPresIBSZFM)
		b.Dec("vCredPresIBSZFM", x.VCredPresIBSZFM)
	}
}

func (b *iniBuilder) gIBSCBS(n string, g *GIBSCBS) {
	if g == nil {
		return
	}
	b.Secao("gIBSCBS" + n)
	b.Dec("vBC", g.VBC)
	b.Dec("vIBS", g.VIBS)

	b.Secao("gIBSUF" + n)
	b.Dec("pIBSUF", g.GIBSUF.PIBSUF)
	b.Dec("vIBSUF", g.GIBSUF.VIBSUF)
	b.ajustes(g.GIBSUF.GDif, g.GIBSUF.GDevTrib, g.GIBSUF.GRed)

	b.Secao("gIBSMun" + n)
	b.Dec("pIBSMun", g.GIBSMun.PIBSMun)
	b.Dec("vIBSMun", g.GIBSMun.VIBSMun)
	b.ajustes(g.GIBSMun.GDif, g.GIBSMun.GDevTrib, g.GIBSMun.GRed)

	b.Secao("gCBS" + n)
	b.Dec("pCBS", g.GCBS.PCBS)
	b.Dec("vCBS", g.GCBS.VCBS)
	b.ajustes(g.GCBS.GDif, g.GCBS.GDevTrib, g.GCBS.GRed)
	if z := g.GCBS.GALCZFMCBS; z != nil {
		b.Secao("gALCZFMCBS" + n)
		b.KVInt("tpALCZFMCBS", z.TpALCZFMCBS)
		b.KVOpt("nProcSuframa", z.NProcSuframa)
		b.Dec("pAliqEfetRegCBS", z.PAliqEfetRegCBS)
		b.Dec("vTribRegCBS", z.VTribRegCBS)
	}
	if r := g.GTribRegular; r != nil {
		b.Secao("gTribRegular" + n)
		b.KV("CSTReg", r.CSTReg)
		b.KV("cClassTribReg", r.CClassTribReg)
		b.Dec("pAliqEfetRegIBSUF", r.PAliqEfetRegIBSUF)
		b.Dec("vTribRegIBSUF", r.VTribRegIBSUF)
		b.Dec("pAliqEfetRegIBSMun", r.PAliqEfetRegIBSMun)
		b.Dec("vTribRegIBSMun", r.VTribRegIBSMun)
		b.Dec("pAliqEfetRegCBS", r.PAliqEfetRegCBS)
		b.Dec("vTribRegCBS", r.VTribRegCBS)
	}
	if c := g.GTribCompraGov; c != nil {
		b.Secao("gTribCompraGov" + n)
		b.Dec("pAliqIBSUF", c.PAliqIBSUF)
		b.Dec("vTribIBSUF", c.VTribIBSUF)
		b.Dec("pAliqIBSMun", c.PAliqIBSMun)
		b.Dec("vTribIBSMun", c.VTribIBSMun)
		b.Dec("pAliqCBS", c.PAliqCBS)
		b.Dec("vTribCBS", c.VTribCBS)
	}
}

// ajustes escreve diferimento, devolução e redução na seção corrente: a
// biblioteca lê os três achatados no grupo do tributo.
func (b *iniBuilder) ajustes(dif *GDif, dev *GDevTrib, red *GRed) {
	if dif != nil {
		b.Dec("pDif", dif.PDif)
		b.Dec("vDif", dif.VDif)
	}
	if dev != nil {
		b.DecOpt("pDevTrib", dev.PDevTrib)
		b.Dec("vDevTrib", dev.VDevTrib)
	}
	if red != nil {
		b.Dec("pRedAliq", red.PRedAliq)
		b.Dec("pAliqEfet", red.PAliqEfet)
	}
}

func (b *iniBuilder) credPres(secao string, c *GCredPres) {
	if c == nil {
		return
	}
	b.Secao(secao)
	b.Dec("pCredPres", c.PCredPres)
	b.DecOpt("vCredPres", c.VCredPres)
	b.DecOpt("vCredPresCondSus", c.VCredPresCondSus)
}

// mono escreve a monofasia. A biblioteca dá a cada combinação de tributo e
// modalidade uma seção (gMonoPadraoIBSQtde, gMonoPadraoIBSAliq...), e o
// contrato segue o XML: gIBSMonoAdRem.gMonoPadrao e assim por diante.
func (b *iniBuilder) mono(n string, m *GIBSCBSMono) {
	if m == nil {
		return
	}
	b.Secao("gIBSCBSMono" + n)
	b.Dec("vTotIBSMonoItem", m.VTotIBSMonoItem)
	b.Dec("vTotCBSMonoItem", m.VTotCBSMonoItem)

	b.monoIBS(n, m.GIBSMonoAdRem, m.GIBSMonoAdValorem)
	b.monoCBS(n, m.GCBSMonoAdRem, m.GCBSMonoAdValorem)
}

func (b *iniBuilder) monoIBS(n string, r *GMonoIBSAdRem, v *GMonoIBSAdValorem) {
	if r != nil {
		if p := r.GMonoPadrao; p != nil {
			b.Secao("gMonoPadraoIBSQtde" + n)
			b.Dec("qBCMono", p.QBCMono)
			b.Dec("adRemIBS", p.AdRemIBS)
			b.Dec("vIBSMono", p.VIBSMono)
		}
		if p := r.GMonoReten; p != nil {
			b.Secao("gMonoRetenIBSQtde" + n)
			b.Dec("qBCMonoReten", p.QBCMonoReten)
			b.Dec("adRemIBSReten", p.AdRemIBSReten)
			b.Dec("vIBSMonoReten", p.VIBSMonoReten)
		}
		b.monoRetIBS("gMonoRetIBSQtde"+n, r.GMonoRet)
		b.bioIBS("gpBioDiferencaIBS"+n, r.GpBioDiferenca)
	}
	if v != nil {
		if p := v.GMonoPadrao; p != nil {
			b.Secao("gMonoPadraoIBSAliq" + n)
			b.Dec("vBCMono", p.VBCMono)
			b.Dec("pAliqMonoUF", p.PAliqMonoUF)
			b.Dec("vIBSMonoUF", p.VIBSMonoUF)
			b.Dec("pAliqMonoMun", p.PAliqMonoMun)
			b.Dec("vIBSMonoMun", p.VIBSMonoMun)
			b.Dec("vIBSMono", p.VIBSMono)
		}
		if p := v.GMonoReten; p != nil {
			b.Secao("gMonoRetenIBSAliq" + n)
			b.Dec("vBCMonoReten", p.VBCMonoReten)
			b.Dec("pAliqMonoReten", p.PAliqMonoReten)
			b.Dec("vIBSMonoReten", p.VIBSMonoReten)
		}
		b.monoRetIBS("gMonoRetIBSAliq"+n, v.GMonoRet)
		b.bioIBS("gpBioDiferencaIBS"+n, v.GpBioDiferenca)
	}
}

func (b *iniBuilder) monoCBS(n string, r *GMonoCBSAdRem, v *GMonoCBSAdValorem) {
	if r != nil {
		if p := r.GMonoPadrao; p != nil {
			b.Secao("gMonoPadraoCBSQtde" + n)
			b.Dec("qBCMono", p.QBCMono)
			b.Dec("adRemCBS", p.AdRemCBS)
			b.Dec("vCBSMono", p.VCBSMono)
		}
		if p := r.GMonoReten; p != nil {
			b.Secao("gMonoRetenCBSQtde" + n)
			b.Dec("qBCMonoReten", p.QBCMonoReten)
			b.Dec("adRemCBSReten", p.AdRemCBSReten)
			b.Dec("vCBSMonoReten", p.VCBSMonoReten)
		}
		b.monoRetCBS("gMonoRetCBSQtde"+n, r.GMonoRet)
		b.bioCBS("gpBioDiferencaCBS"+n, r.GpBioDiferenca)
	}
	if v != nil {
		if p := v.GMonoPadrao; p != nil {
			b.Secao("gMonoPadraoCBSAliq" + n)
			b.Dec("vBCMono", p.VBCMono)
			b.Dec("pAliqMonoCBS", p.PAliqMonoCBS)
			b.Dec("vCBSMono", p.VCBSMono)
		}
		if p := v.GMonoReten; p != nil {
			b.Secao("gMonoRetenCBSAliq" + n)
			b.Dec("vBCMonoReten", p.VBCMonoReten)
			b.Dec("pAliqMonoReten", p.PAliqMonoReten)
			b.Dec("vCBSMonoReten", p.VCBSMonoReten)
		}
		b.monoRetCBS("gMonoRetCBSAliq"+n, v.GMonoRet)
		b.bioCBS("gpBioDiferencaCBS"+n, v.GpBioDiferenca)
	}
}

func (b *iniBuilder) monoRetIBS(secao string, r *GMonoRetIBS) {
	if r != nil {
		b.Secao(secao)
		b.Dec("vIBSMonoRet", r.VIBSMonoRet)
	}
}

func (b *iniBuilder) monoRetCBS(secao string, r *GMonoRetCBS) {
	if r != nil {
		b.Secao(secao)
		b.Dec("vCBSMonoRet", r.VCBSMonoRet)
	}
}

func (b *iniBuilder) bioIBS(secao string, g *GpBioDiferencaIBS) {
	if g != nil {
		b.Secao(secao)
		b.Dec("qBCBioComb", g.QBCBioComb)
		b.Dec("vIBSDiferenca", g.VIBSDiferenca)
	}
}

func (b *iniBuilder) bioCBS(secao string, g *GpBioDiferencaCBS) {
	if g != nil {
		b.Secao(secao)
		b.Dec("qBCBioComb", g.QBCBioComb)
		b.Dec("vCBSDiferenca", g.VCBSDiferenca)
	}
}

// --- totais, transporte, pagamento --------------------------------------------

func (b *iniBuilder) total(t Total) {
	i := t.ICMSTot
	b.Secao("Total")
	b.Dec("vBC", i.VBC)
	b.Dec("vICMS", i.VICMS)
	b.Dec("vICMSDeson", i.VICMSDeson)
	b.DecOpt("vFCPUFDest", i.VFCPUFDest)
	b.DecOpt("vICMSUFDest", i.VICMSUFDest)
	b.DecOpt("vICMSUFRemet", i.VICMSUFRemet)
	b.Dec("vFCP", i.VFCP)
	b.Dec("vBCST", i.VBCST)
	b.Dec("vST", i.VST)
	b.Dec("vFCPST", i.VFCPST)
	b.Dec("vFCPSTRet", i.VFCPSTRet)
	b.DecOpt("qBCMono", i.QBCMono)
	b.DecOpt("vICMSMono", i.VICMSMono)
	b.DecOpt("qBCMonoReten", i.QBCMonoReten)
	b.DecOpt("vICMSMonoReten", i.VICMSMonoReten)
	b.DecOpt("qBCMonoRet", i.QBCMonoRet)
	b.DecOpt("vICMSMonoRet", i.VICMSMonoRet)
	b.Dec("vProd", i.VProd)
	b.Dec("vFrete", i.VFrete)
	b.Dec("vSeg", i.VSeg)
	b.Dec("vDesc", i.VDesc)
	b.Dec("vII", i.VII)
	b.Dec("vIPI", i.VIPI)
	b.Dec("vIPIDevol", i.VIPIDevol)
	b.Dec("vPIS", i.VPIS)
	b.Dec("vCOFINS", i.VCOFINS)
	b.Dec("vOutro", i.VOutro)
	b.Dec("vNF", i.VNF)
	b.DecOpt("vTotTrib", i.VTotTrib)
	b.DecOpt("vNFTot", t.VNFTot)

	if r := t.RetTrib; r != nil {
		b.Secao("retTrib")
		b.DecOpt("vRetPIS", r.VRetPIS)
		b.DecOpt("vRetCOFINS", r.VRetCOFINS)
		b.DecOpt("vRetCSLL", r.VRetCSLL)
		b.DecOpt("vBCIRRF", r.VBCIRRF)
		b.DecOpt("vIRRF", r.VIRRF)
		b.DecOpt("vBCRetPrev", r.VBCRetPrev)
		b.DecOpt("vRetPrev", r.VRetPrev)
	}
	if s := t.ISTot; s != nil {
		b.Secao("ISTot")
		b.Dec("vIS", s.VIS)
	}
	b.ibscbsTot(t.IBSCBSTot)
}

func (b *iniBuilder) ibscbsTot(t *IBSCBSTot) {
	if t == nil {
		return
	}
	b.Secao("IBSCBSTot")
	b.Dec("vBCIBSCBS", t.VBCIBSCBS)
	if g := t.GIBS; g != nil {
		b.Secao("gIBS")
		b.Dec("vIBS", g.VIBS)
		b.Dec("vCredPres", g.VCredPres)
		b.Dec("vCredPresCondSus", g.VCredPresCondSus)
		b.Secao("gIBSUFTot")
		b.Dec("vDif", g.GIBSUF.VDif)
		b.Dec("vDevTrib", g.GIBSUF.VDevTrib)
		b.Dec("vIBSUF", g.GIBSUF.VIBSUF)
		b.Secao("gIBSMunTot")
		b.Dec("vDif", g.GIBSMun.VDif)
		b.Dec("vDevTrib", g.GIBSMun.VDevTrib)
		b.Dec("vIBSMun", g.GIBSMun.VIBSMun)
	}
	if g := t.GCBS; g != nil {
		b.Secao("gCBSTot")
		b.Dec("vDif", g.VDif)
		b.Dec("vDevTrib", g.VDevTrib)
		b.Dec("vCBS", g.VCBS)
		b.Dec("vCredPres", g.VCredPres)
		b.Dec("vCredPresCondSus", g.VCredPresCondSus)
	}
	if g := t.GMono; g != nil {
		b.Secao("gMono")
		b.Dec("vIBSMono", g.VIBSMono)
		b.Dec("vCBSMono", g.VCBSMono)
		b.Dec("vIBSMonoReten", g.VIBSMonoReten)
		b.Dec("vCBSMonoReten", g.VCBSMonoReten)
		b.Dec("vIBSMonoRet", g.VIBSMonoRet)
		b.Dec("vCBSMonoRet", g.VCBSMonoRet)
	}
	if g := t.GEstornoCred; g != nil {
		b.Secao("gEstornoCredTot")
		b.Dec("vIBSEstCred", g.VIBSEstCred)
		b.Dec("vCBSEstCred", g.VCBSEstCred)
	}
}

func (b *iniBuilder) transp(t Transp) {
	b.Secao("Transportador")
	b.KVInt("modFrete", t.ModFrete)
	if x := t.Transporta; x != nil {
		// O transportador é o único lugar onde a biblioteca lê CNPJ e CPF numa
		// chave só.
		b.KVOpt("CNPJCPF", cmp.Or(x.CNPJ, x.CPF))
		b.KVOpt("xNome", x.XNome)
		b.KVOpt("IE", x.IE)
		b.KVOpt("xEnder", x.XEnder)
		b.KVOpt("xMun", x.XMun)
		b.KVOpt("UF", x.UF)
	}
	if r := t.RetTransp; r != nil {
		b.Dec("vServ", r.VServ)
		b.Dec("vBCRet", r.VBCRet)
		b.Dec("pICMSRet", r.PICMSRet)
		b.Dec("vICMSRet", r.VICMSRet)
		b.KV("CFOP", r.CFOP)
		b.KV("cMunFG", r.CMunFG)
	}
	if v := t.VeicTransp; v != nil {
		b.KV("Placa", v.Placa)
		b.KVOpt("UFPlaca", v.UF)
		b.KVOpt("RNTC", v.RNTC)
	}
	b.KVOpt("vagao", t.Vagao)
	b.KVOpt("balsa", t.Balsa)
	for j, r := range t.Reboque {
		b.Secao("Reboque" + inifmt.Seq3(j+1))
		b.KV("placa", r.Placa)
		b.KVOpt("UF", r.UF)
		b.KVOpt("RNTC", r.RNTC)
	}
	for i, v := range t.Vol {
		n := inifmt.Seq3(i + 1)
		b.Secao("Volume" + n)
		b.KVIntOpt("qVol", v.QVol)
		b.KVOpt("esp", v.Esp)
		b.KVOpt("Marca", v.Marca)
		b.KVOpt("nVol", v.NVol)
		b.DecOpt("pesoL", v.PesoL)
		b.DecOpt("pesoB", v.PesoB)
		for j, l := range v.Lacres {
			b.Secao("lacres" + n + inifmt.Seq3(j+1))
			b.KV("nLacre", l)
		}
	}
}

func (b *iniBuilder) cobr(c *Cobr) {
	if c == nil {
		return
	}
	if f := c.Fat; f != nil {
		b.Secao("Fatura")
		b.KVOpt("nFat", f.NFat)
		b.DecOpt("vOrig", f.VOrig)
		b.DecOpt("vDesc", f.VDesc)
		b.DecOpt("vLiq", f.VLiq)
	}
	for i, d := range c.Dup {
		b.Secao("Duplicata" + inifmt.Seq3(i+1))
		b.KV("nDup", d.NDup)
		b.DataOpt("dVenc", d.DVenc)
		b.Dec("vDup", d.VDup)
	}
}

func (b *iniBuilder) pag(p Pag) {
	for i, d := range p.DetPag {
		b.Secao("pag" + inifmt.Seq3(i+1))
		b.KV("tpag", d.TPag)
		b.KVOpt("xPag", d.XPag)
		b.Dec("vPag", d.VPag)
		b.DataOpt("dPag", d.DPag)
		b.KVOpt("CNPJPag", d.CNPJPag)
		b.KVOpt("UFPag", d.UFPag)
		b.IntPtr("indPag", d.IndPag)
		if c := d.Card; c != nil {
			b.KVInt("tpIntegra", c.TpIntegra)
			b.KVOpt("CNPJ", c.CNPJ)
			b.KVOpt("tBand", c.TBand)
			b.KVOpt("cAut", c.CAut)
			b.KVOpt("CNPJReceb", c.CNPJReceb)
			b.KVOpt("idTermPag", c.IDTermPag)
		}
		// O troco é da nota, não da forma de pagamento; a biblioteca o lê de
		// qualquer seção pag, e ele vai na primeira.
		if i == 0 {
			b.DecOpt("vTroco", p.VTroco)
		}
	}
}

func (b *iniBuilder) infAdic(a *InfAdic) {
	if a == nil {
		return
	}
	b.Secao("DadosAdicionais")
	b.KVOpt("infAdFisco", a.InfAdFisco)
	b.KVOpt("infCpl", a.InfCpl)
	for i, o := range a.ObsCont {
		b.obs("obsCont"+inifmt.Seq3(i+1), &o)
	}
	for i, o := range a.ObsFisco {
		b.obs("obsFisco"+inifmt.Seq3(i+1), &o)
	}
	for i, r := range a.ProcRef {
		b.Secao("procRef" + inifmt.Seq3(i+1))
		b.KV("nProc", r.NProc)
		b.KVInt("indProc", r.IndProc)
		b.KVOpt("tpAto", r.TpAto)
	}
}
