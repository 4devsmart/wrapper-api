// Package nfe modela a NF-e modelo 55 com os nomes do leiaute (infNFe: ide,
// emit, dest, det, total, transp, cobr, pag, infAdic), no estilo do contrato da
// Nuvem Fiscal, e traduz esse JSON para o INI que a ACBrLibNFe carrega
// (NFE_CarregarINI).
//
// O contrato cobre o que o leitor de INI da biblioteca lê, e só isso: campo do
// XSD que a biblioteca não lê não tem como chegar ao XML, e aceitá-lo seria
// descartar o dado em silêncio. As duas direções são medidas mecanicamente: o
// lockstep compara o INI gerado com as chaves que o fonte da biblioteca lê, e
// o espelho preenche o modelo inteiro e cobra cada campo no INI.
//
// Números decimais são float64 e viajam sem arredondar: a NF-e tem quantidade
// com quatro casas e valor unitário com até dez, e cortar em duas mudaria o
// documento. Código com zero à esquerda (CST, NCM, CFOP, CEP) é string.
package nfe

// PedidoEmissao é o corpo da emissão da NF-e modelo 55.
type PedidoEmissao struct {
	Ambiente   string `json:"ambiente" enum:"Ambiente"`
	Referencia string `json:"referencia,omitempty"` // id externo do cliente
	InfNFe     InfNFe `json:"infNFe"`
}

// InfNFe são as informações da NF-e. A versão do leiaute é sempre 4.00, o
// modelo é sempre 55 e o cUF sai da UF do emitente: nenhum dos três é pedido.
type InfNFe struct {
	Ide         Ide           `json:"ide"`
	Emit        Emitente      `json:"emit"`
	Dest        *Destinatario `json:"dest,omitempty"`
	Retirada    *Local        `json:"retirada,omitempty"`
	Entrega     *Local        `json:"entrega,omitempty"`
	AutXML      []AutXML      `json:"autXML,omitempty"` // até 10 autorizados a obter o XML
	Det         []Det         `json:"det"`
	Total       Total         `json:"total"`
	Transp      Transp        `json:"transp"`
	Cobr        *Cobr         `json:"cobr,omitempty"`
	Pag         Pag           `json:"pag"`
	InfIntermed *InfIntermed  `json:"infIntermed,omitempty"`
	InfAdic     *InfAdic      `json:"infAdic,omitempty"`
	Exporta     *Exporta      `json:"exporta,omitempty"`
	Compra      *Compra       `json:"compra,omitempty"`
	InfRespTec  *InfRespTec   `json:"infRespTec,omitempty"`
}

// Ide é a identificação da NF-e.
//
// Os campos cujo zero é valor válido e cujo padrão da biblioteca NÃO é zero
// são ponteiros: tpNF=0 é nota de entrada, e um inteiro comum não distinguiria
// "entrada" de "não informado", que a biblioteca trata como saída.
type Ide struct {
	CNF            int             `json:"cNF,omitempty"` // código numérico da chave; omitido, a biblioteca gera
	NatOp          string          `json:"natOp"`
	Serie          int             `json:"serie"`
	NNF            int             `json:"nNF"`
	DhEmi          string          `json:"dhEmi,omitempty" fmt:"data-hora"` // omitido = agora
	DhSaiEnt       string          `json:"dhSaiEnt,omitempty" fmt:"data-hora"`
	DPrevEntrega   string          `json:"dPrevEntrega,omitempty" fmt:"data"`
	TpNF           *int            `json:"tpNF,omitempty"`   // 0=entrada, 1=saída; omitido = 1
	IDDest         int             `json:"idDest"`           // 1=interna, 2=interestadual, 3=exterior
	CMunFG         string          `json:"cMunFG,omitempty"` // omitido = município do emitente
	CMunFGIBS      string          `json:"cMunFGIBS,omitempty"`
	TpImp          *int            `json:"tpImp,omitempty"`  // formato do DANFE; omitido = 1 (retrato)
	TpEmis         int             `json:"tpEmis,omitempty"` // omitido = 1 (normal)
	FinNFe         int             `json:"finNFe"`
	TpNFDebito     string          `json:"tpNFDebito,omitempty"`
	TpNFCredito    string          `json:"tpNFCredito,omitempty"`
	IndFinal       int             `json:"indFinal"` // 0=normal, 1=consumidor final
	IndPres        int             `json:"indPres"`
	IndIntermed    *int            `json:"indIntermed,omitempty"` // 0=sem intermediador, 1=em plataforma de terceiros
	CIndOp         string          `json:"cIndOp,omitempty"`
	ProcEmi        int             `json:"procEmi,omitempty"` // 0=aplicativo do contribuinte
	VerProc        string          `json:"verProc,omitempty"` // omitido = versão deste emissor
	DhCont         string          `json:"dhCont,omitempty" fmt:"data-hora"`
	XJust          string          `json:"xJust,omitempty"`
	NFref          []NFref         `json:"NFref,omitempty"`
	GCompraGov     *GCompraGov     `json:"gCompraGov,omitempty"`
	GPagAntecipado *GPagAntecipado `json:"gPagAntecipado,omitempty"`
}

// NFref é um documento referenciado: exatamente um dos campos.
type NFref struct {
	RefNFe    string  `json:"refNFe,omitempty"`    // chave da NF-e
	RefNFeSig string  `json:"refNFeSig,omitempty"` // chave da NF-e com código numérico sigiloso
	RefNF     *RefNF  `json:"refNF,omitempty"`     // NF modelo 1/1A ou 2
	RefNFP    *RefNFP `json:"refNFP,omitempty"`    // NF de produtor rural
	RefCTe    string  `json:"refCTe,omitempty"`    // chave do CT-e
	RefECF    *RefECF `json:"refECF,omitempty"`    // cupom fiscal
}

// RefNF é a nota modelo 1/1A ou 2 referenciada.
type RefNF struct {
	CUF   int    `json:"cUF"`
	AAMM  string `json:"AAMM"`
	CNPJ  string `json:"CNPJ"`
	Mod   string `json:"mod"` // 01 ou 02
	Serie int    `json:"serie"`
	NNF   int    `json:"nNF"`
}

// RefNFP é a nota de produtor rural referenciada.
type RefNFP struct {
	CUF   int    `json:"cUF"`
	AAMM  string `json:"AAMM"`
	CNPJ  string `json:"CNPJ,omitempty"`
	CPF   string `json:"CPF,omitempty"`
	IE    string `json:"IE"`
	Mod   string `json:"mod"` // 04 ou 01
	Serie int    `json:"serie"`
	NNF   int    `json:"nNF"`
}

// RefECF é o cupom fiscal vinculado.
type RefECF struct {
	Mod  string `json:"mod"` // 2B, 2C ou 2D
	NECF string `json:"nECF"`
	NCOO string `json:"nCOO"`
}

// GCompraGov é a compra governamental (Reforma Tributária).
type GCompraGov struct {
	TpEnteGov int      `json:"tpEnteGov"`
	PRedutor  float64  `json:"pRedutor"`
	TpOperGov int      `json:"tpOperGov"`
	RefDFeAnt []string `json:"refDFeAnt,omitempty"` // chaves dos documentos anteriores
}

// GPagAntecipado são as notas de antecipação de pagamento referenciadas.
type GPagAntecipado struct {
	RefNFe []string `json:"refNFe"`
}

// Endereco é o endereço do emitente e do destinatário.
type Endereco struct {
	XLgr    string `json:"xLgr"`
	Nro     string `json:"nro"`
	XCpl    string `json:"xCpl,omitempty"`
	XBairro string `json:"xBairro"`
	CMun    string `json:"cMun"`
	XMun    string `json:"xMun"`
	UF      string `json:"UF"`
	CEP     string `json:"CEP,omitempty"`
	CPais   int    `json:"cPais,omitempty"` // tabela BACEN; omitido = 1058 (Brasil)
	XPais   string `json:"xPais,omitempty"`
	Fone    string `json:"fone,omitempty"`
}

// Emitente é o emitente da NF-e: um CNPJ ou um CPF.
type Emitente struct {
	CNPJ      string   `json:"CNPJ,omitempty"`
	CPF       string   `json:"CPF,omitempty"`
	XNome     string   `json:"xNome"`
	XFant     string   `json:"xFant,omitempty"`
	EnderEmit Endereco `json:"enderEmit"`
	IE        string   `json:"IE,omitempty"`
	IEST      string   `json:"IEST,omitempty"` // IE do substituto tributário na UF de destino
	IM        string   `json:"IM,omitempty"`
	CNAE      string   `json:"CNAE,omitempty"`
	CRT       int      `json:"CRT"` // 1=Simples Nacional, 2=SN com excesso, 3=normal, 4=MEI
	ISUFEmit  string   `json:"ISUFEmit,omitempty"`
}

// Destinatario é o destinatário: um CNPJ, um CPF ou um idEstrangeiro.
type Destinatario struct {
	CNPJ          string    `json:"CNPJ,omitempty"`
	CPF           string    `json:"CPF,omitempty"`
	IDEstrangeiro string    `json:"idEstrangeiro,omitempty"`
	XNome         string    `json:"xNome,omitempty"`
	EnderDest     *Endereco `json:"enderDest,omitempty"`
	IndIEDest     int       `json:"indIEDest,omitempty"` // 1=contribuinte, 2=isento, 9=não contribuinte; omitido = 1
	IE            string    `json:"IE,omitempty"`
	ISUF          string    `json:"ISUF,omitempty"`
	IM            string    `json:"IM,omitempty"`
	Email         string    `json:"email,omitempty"`
}

// Local é o local de retirada ou de entrega.
type Local struct {
	CNPJ    string `json:"CNPJ,omitempty"`
	CPF     string `json:"CPF,omitempty"`
	XNome   string `json:"xNome,omitempty"`
	XLgr    string `json:"xLgr"`
	Nro     string `json:"nro"`
	XCpl    string `json:"xCpl,omitempty"`
	XBairro string `json:"xBairro"`
	CMun    string `json:"cMun"`
	XMun    string `json:"xMun"`
	UF      string `json:"UF"`
	CEP     string `json:"CEP,omitempty"`
	CPais   int    `json:"cPais,omitempty"`
	XPais   string `json:"xPais,omitempty"`
	Fone    string `json:"fone,omitempty"`
	Email   string `json:"email,omitempty"`
	IE      string `json:"IE,omitempty"`
}

// AutXML é quem pode obter o XML da nota: um CNPJ ou um CPF.
type AutXML struct {
	CNPJ string `json:"CNPJ,omitempty"`
	CPF  string `json:"CPF,omitempty"`
}

// Det é um item da nota. A ordem na lista é o nItem: a biblioteca numera os
// itens pela posição, e um nItem informado fora de ordem seria ignorado.
type Det struct {
	Prod            Prod             `json:"prod"`
	Imposto         Imposto          `json:"imposto"`
	ImpostoDevol    *ImpostoDevol    `json:"impostoDevol,omitempty"`
	InfAdProd       string           `json:"infAdProd,omitempty"`
	ObsItem         *ObsItem         `json:"obsItem,omitempty"`
	VItem           float64          `json:"vItem,omitempty"` // valor do item na Reforma Tributária
	DFeReferenciado *DFeReferenciado `json:"DFeReferenciado,omitempty"`
}

// Prod é o produto ou serviço do item.
type Prod struct {
	CProd            string      `json:"cProd"`
	CEAN             string      `json:"cEAN,omitempty"` // GTIN; omitido = SEM GTIN
	CBarra           string      `json:"cBarra,omitempty"`
	XProd            string      `json:"xProd"`
	NCM              string      `json:"NCM"`
	NVE              []string    `json:"NVE,omitempty"` // até 8
	CEST             string      `json:"CEST,omitempty"`
	IndEscala        string      `json:"indEscala,omitempty"` // S ou N
	CNPJFab          string      `json:"CNPJFab,omitempty"`
	CBenef           string      `json:"cBenef,omitempty"`
	GCred            []GCred     `json:"gCred,omitempty"` // até 4
	TpCredPresIBSZFM string      `json:"tpCredPresIBSZFM,omitempty"`
	EXTIPI           string      `json:"EXTIPI,omitempty"`
	CFOP             string      `json:"CFOP"`
	UCom             string      `json:"uCom"`
	QCom             float64     `json:"qCom"`
	VUnCom           float64     `json:"vUnCom"`
	VProd            float64     `json:"vProd"`
	CEANTrib         string      `json:"cEANTrib,omitempty"`
	CBarraTrib       string      `json:"cBarraTrib,omitempty"`
	UTrib            string      `json:"uTrib,omitempty"`   // omitido = uCom
	QTrib            float64     `json:"qTrib,omitempty"`   // omitido = qCom
	VUnTrib          float64     `json:"vUnTrib,omitempty"` // omitido = vUnCom
	VFrete           float64     `json:"vFrete,omitempty"`
	VSeg             float64     `json:"vSeg,omitempty"`
	VDesc            float64     `json:"vDesc,omitempty"`
	VOutro           float64     `json:"vOutro,omitempty"`
	IndTot           *int        `json:"indTot,omitempty"` // 1 = compõe o total da nota; omitido = 1
	IndBemMovelUsado *int        `json:"indBemMovelUsado,omitempty"`
	DI               []DI        `json:"DI,omitempty"`
	DetExport        []DetExport `json:"detExport,omitempty"`
	XPed             string      `json:"xPed,omitempty"`
	NItemPed         string      `json:"nItemPed,omitempty"`
	NFCI             string      `json:"nFCI,omitempty"`
	Rastro           []Rastro    `json:"rastro,omitempty"`
	VeicProd         *VeicProd   `json:"veicProd,omitempty"`
	Med              *Med        `json:"med,omitempty"`
	Arma             []Arma      `json:"arma,omitempty"`
	Comb             *Comb       `json:"comb,omitempty"`
	NRECOPI          string      `json:"nRECOPI,omitempty"`
}

// GCred é o crédito presumido do ICMS do item.
type GCred struct {
	CCredPresumido string  `json:"cCredPresumido"`
	PCredPresumido float64 `json:"pCredPresumido"`
	VCredPresumido float64 `json:"vCredPresumido"`
}

// DI é a declaração de importação.
type DI struct {
	NDI          string  `json:"nDI"`
	DDI          string  `json:"dDI" fmt:"data"`
	XLocDesemb   string  `json:"xLocDesemb"`
	UFDesemb     string  `json:"UFDesemb"`
	DDesemb      string  `json:"dDesemb" fmt:"data"`
	TpViaTransp  int     `json:"tpViaTransp"`
	VAFRMM       float64 `json:"vAFRMM,omitempty"`
	TpIntermedio int     `json:"tpIntermedio"`
	CNPJ         string  `json:"CNPJ,omitempty"` // adquirente ou encomendante
	UFTerceiro   string  `json:"UFTerceiro,omitempty"`
	CExportador  string  `json:"cExportador"`
	Adi          []Adi   `json:"adi"`
}

// Adi é uma adição da DI.
type Adi struct {
	NAdicao     int     `json:"nAdicao,omitempty"`
	NSeqAdic    int     `json:"nSeqAdic"`
	CFabricante string  `json:"cFabricante"`
	VDescDI     float64 `json:"vDescDI,omitempty"`
	NDraw       string  `json:"nDraw,omitempty"`
}

// DetExport é o detalhe da exportação do item.
type DetExport struct {
	NDraw     string     `json:"nDraw,omitempty"`
	ExportInd *ExportInd `json:"exportInd,omitempty"`
}

// ExportInd é a exportação indireta.
type ExportInd struct {
	NRE     string  `json:"nRE"`
	ChNFe   string  `json:"chNFe"`
	QExport float64 `json:"qExport"`
}

// Rastro é o lote de produto rastreável.
type Rastro struct {
	NLote  string  `json:"nLote"`
	QLote  float64 `json:"qLote"`
	DFab   string  `json:"dFab" fmt:"data"`
	DVal   string  `json:"dVal" fmt:"data"`
	CAgreg string  `json:"cAgreg,omitempty"`
}

// VeicProd é o veículo novo.
type VeicProd struct {
	TpOp         int    `json:"tpOp"`
	Chassi       string `json:"chassi"`
	CCor         string `json:"cCor"`
	XCor         string `json:"xCor"`
	Pot          string `json:"pot"`
	Cilin        string `json:"cilin"`
	PesoL        string `json:"pesoL"`
	PesoB        string `json:"pesoB"`
	NSerie       string `json:"nSerie"`
	TpComb       string `json:"tpComb"`
	NMotor       string `json:"nMotor"`
	CMT          string `json:"CMT"`
	Dist         string `json:"dist"`
	AnoMod       int    `json:"anoMod"`
	AnoFab       int    `json:"anoFab"`
	TpPint       string `json:"tpPint"`
	TpVeic       int    `json:"tpVeic"`
	EspVeic      int    `json:"espVeic"`
	VIN          string `json:"VIN"`
	CondVeic     int    `json:"condVeic"`
	CMod         string `json:"cMod"`
	CCorDENATRAN string `json:"cCorDENATRAN"`
	Lota         int    `json:"lota"`
	TpRest       int    `json:"tpRest"`
}

// Med é o medicamento.
type Med struct {
	CProdANVISA    string  `json:"cProdANVISA"`
	XMotivoIsencao string  `json:"xMotivoIsencao,omitempty"`
	VPMC           float64 `json:"vPMC"`
}

// Arma é o armamento.
type Arma struct {
	TpArma int    `json:"tpArma"` // 0=uso permitido, 1=uso restrito
	NSerie string `json:"nSerie"`
	NCano  string `json:"nCano"`
	Descr  string `json:"descr"`
}

// Comb é o combustível.
type Comb struct {
	CProdANP   string      `json:"cProdANP"`
	DescANP    string      `json:"descANP"`
	PGLP       float64     `json:"pGLP,omitempty"`
	PGNn       float64     `json:"pGNn,omitempty"`
	PGNi       float64     `json:"pGNi,omitempty"`
	VPart      float64     `json:"vPart,omitempty"`
	CODIF      string      `json:"CODIF,omitempty"`
	QTemp      float64     `json:"qTemp,omitempty"`
	UFCons     string      `json:"UFCons"`
	CIDE       *CIDE       `json:"CIDE,omitempty"`
	Encerrante *Encerrante `json:"encerrante,omitempty"`
	PBio       float64     `json:"pBio,omitempty"`
	OrigComb   []OrigComb  `json:"origComb,omitempty"`
}

// CIDE é a CIDE do combustível.
type CIDE struct {
	QBCProd   float64 `json:"qBCProd"`
	VAliqProd float64 `json:"vAliqProd"`
	VCIDE     float64 `json:"vCIDE"`
}

// Encerrante é o encerrante da bomba de combustível.
type Encerrante struct {
	NBico   int     `json:"nBico"`
	NBomba  int     `json:"nBomba,omitempty"`
	NTanque int     `json:"nTanque"`
	VEncIni float64 `json:"vEncIni"`
	VEncFin float64 `json:"vEncFin"`
}

// OrigComb é a origem do combustível.
type OrigComb struct {
	IndImport int     `json:"indImport"` // 0=nacional, 1=importado
	CUFOrig   string  `json:"cUFOrig"`
	POrig     float64 `json:"pOrig"`
}

// Imposto são os tributos do item.
type Imposto struct {
	VTotTrib   float64     `json:"vTotTrib,omitempty"`
	ICMS       *ICMS       `json:"ICMS,omitempty"`
	IPI        *IPI        `json:"IPI,omitempty"`
	II         *II         `json:"II,omitempty"`
	PIS        *PIS        `json:"PIS,omitempty"`
	PISST      *PISST      `json:"PISST,omitempty"`
	COFINS     *COFINS     `json:"COFINS,omitempty"`
	COFINSST   *COFINSST   `json:"COFINSST,omitempty"`
	ICMSUFDest *ICMSUFDest `json:"ICMSUFDest,omitempty"`
	IS         *IS         `json:"IS,omitempty"`
	IBSCBS     *IBSCBS     `json:"IBSCBS,omitempty"`
}

// IPI é o IPI do item: IPITrib ou IPINT.
type IPI struct {
	CNPJProd string   `json:"CNPJProd,omitempty"`
	CSelo    string   `json:"cSelo,omitempty"`
	QSelo    int      `json:"qSelo,omitempty"`
	CEnq     string   `json:"cEnq"`
	IPITrib  *IPITrib `json:"IPITrib,omitempty"`
	IPINT    *IPINT   `json:"IPINT,omitempty"`
}

// IPITrib é o IPI tributado: por alíquota (vBC e pIPI) ou por unidade (qUnid e vUnid).
type IPITrib struct {
	CST   string  `json:"CST"`
	VBC   float64 `json:"vBC,omitempty"`
	PIPI  float64 `json:"pIPI,omitempty"`
	QUnid float64 `json:"qUnid,omitempty"`
	VUnid float64 `json:"vUnid,omitempty"`
	VIPI  float64 `json:"vIPI"`
}

// IPINT é o IPI não tributado.
type IPINT struct {
	CST string `json:"CST"`
}

// II é o imposto de importação.
type II struct {
	VBC      float64 `json:"vBC"`
	VDespAdu float64 `json:"vDespAdu"`
	VII      float64 `json:"vII"`
	VIOF     float64 `json:"vIOF"`
}

// PIS é o PIS do item: exatamente um dos grupos.
type PIS struct {
	PISAliq *PISAliq `json:"PISAliq,omitempty"`
	PISQtde *PISQtde `json:"PISQtde,omitempty"`
	PISNT   *PISNT   `json:"PISNT,omitempty"`
	PISOutr *PISOutr `json:"PISOutr,omitempty"`
}

// PISAliq é o PIS por alíquota (CST 01 e 02).
type PISAliq struct {
	CST  string  `json:"CST"`
	VBC  float64 `json:"vBC"`
	PPIS float64 `json:"pPIS"`
	VPIS float64 `json:"vPIS"`
}

// PISQtde é o PIS por quantidade (CST 03).
type PISQtde struct {
	CST       string  `json:"CST"`
	QBCProd   float64 `json:"qBCProd"`
	VAliqProd float64 `json:"vAliqProd"`
	VPIS      float64 `json:"vPIS"`
}

// PISNT é o PIS não tributado (CST 04 a 09).
type PISNT struct {
	CST string `json:"CST"`
}

// PISOutr é o PIS das outras operações: por alíquota (vBC e pPIS) ou por
// quantidade (qBCProd e vAliqProd).
type PISOutr struct {
	CST       string  `json:"CST"`
	VBC       float64 `json:"vBC,omitempty"`
	PPIS      float64 `json:"pPIS,omitempty"`
	QBCProd   float64 `json:"qBCProd,omitempty"`
	VAliqProd float64 `json:"vAliqProd,omitempty"`
	VPIS      float64 `json:"vPIS"`
}

// PISST é o PIS substituição tributária.
type PISST struct {
	VBC          float64 `json:"vBC,omitempty"`
	PPIS         float64 `json:"pPIS,omitempty"`
	QBCProd      float64 `json:"qBCProd,omitempty"`
	VAliqProd    float64 `json:"vAliqProd,omitempty"`
	VPIS         float64 `json:"vPIS"`
	IndSomaPISST *int    `json:"indSomaPISST,omitempty"`
}

// COFINS é a COFINS do item: exatamente um dos grupos.
type COFINS struct {
	COFINSAliq *COFINSAliq `json:"COFINSAliq,omitempty"`
	COFINSQtde *COFINSQtde `json:"COFINSQtde,omitempty"`
	COFINSNT   *COFINSNT   `json:"COFINSNT,omitempty"`
	COFINSOutr *COFINSOutr `json:"COFINSOutr,omitempty"`
}

// COFINSAliq é a COFINS por alíquota (CST 01 e 02).
type COFINSAliq struct {
	CST     string  `json:"CST"`
	VBC     float64 `json:"vBC"`
	PCOFINS float64 `json:"pCOFINS"`
	VCOFINS float64 `json:"vCOFINS"`
}

// COFINSQtde é a COFINS por quantidade (CST 03).
type COFINSQtde struct {
	CST       string  `json:"CST"`
	QBCProd   float64 `json:"qBCProd"`
	VAliqProd float64 `json:"vAliqProd"`
	VCOFINS   float64 `json:"vCOFINS"`
}

// COFINSNT é a COFINS não tributada (CST 04 a 09).
type COFINSNT struct {
	CST string `json:"CST"`
}

// COFINSOutr é a COFINS das outras operações.
type COFINSOutr struct {
	CST       string  `json:"CST"`
	VBC       float64 `json:"vBC,omitempty"`
	PCOFINS   float64 `json:"pCOFINS,omitempty"`
	QBCProd   float64 `json:"qBCProd,omitempty"`
	VAliqProd float64 `json:"vAliqProd,omitempty"`
	VCOFINS   float64 `json:"vCOFINS"`
}

// COFINSST é a COFINS substituição tributária.
type COFINSST struct {
	VBC             float64 `json:"vBC,omitempty"`
	PCOFINS         float64 `json:"pCOFINS,omitempty"`
	QBCProd         float64 `json:"qBCProd,omitempty"`
	VAliqProd       float64 `json:"vAliqProd,omitempty"`
	VCOFINS         float64 `json:"vCOFINS"`
	IndSomaCOFINSST *int    `json:"indSomaCOFINSST,omitempty"`
}

// ICMSUFDest é a partilha do ICMS da operação interestadual com consumidor
// final não contribuinte (DIFAL).
type ICMSUFDest struct {
	VBCUFDest      float64 `json:"vBCUFDest"`
	VBCFCPUFDest   float64 `json:"vBCFCPUFDest,omitempty"`
	PFCPUFDest     float64 `json:"pFCPUFDest,omitempty"`
	PICMSUFDest    float64 `json:"pICMSUFDest"`
	PICMSInter     float64 `json:"pICMSInter"`
	PICMSInterPart float64 `json:"pICMSInterPart"`
	VFCPUFDest     float64 `json:"vFCPUFDest,omitempty"`
	VICMSUFDest    float64 `json:"vICMSUFDest"`
	VICMSUFRemet   float64 `json:"vICMSUFRemet"`
}

// IS é o Imposto Seletivo do item.
type IS struct {
	CSTIS        string  `json:"CSTIS"`
	CClassTribIS string  `json:"cClassTribIS"`
	VBCIS        float64 `json:"vBCIS,omitempty"`
	PIS          float64 `json:"pIS,omitempty"`
	AdRemIS      float64 `json:"adRemIS,omitempty"`
	UTrib        string  `json:"uTrib,omitempty"`
	QTrib        float64 `json:"qTrib,omitempty"`
	VIS          float64 `json:"vIS"`
}

// IBSCBS é a tributação do item pelo IBS e pela CBS.
type IBSCBS struct {
	CST             string           `json:"CST"`
	CClassTrib      string           `json:"cClassTrib"`
	IndDoacao       *int             `json:"indDoacao,omitempty"`
	GIBSCBS         *GIBSCBS         `json:"gIBSCBS,omitempty"`
	GIBSCBSMono     *GIBSCBSMono     `json:"gIBSCBSMono,omitempty"`
	GTransfCred     *GTransfCred     `json:"gTransfCred,omitempty"`
	GAjusteCompet   *GAjusteCompet   `json:"gAjusteCompet,omitempty"`
	GEstornoCred    *GEstornoCred    `json:"gEstornoCred,omitempty"`
	GCredPresOper   *GCredPresOper   `json:"gCredPresOper,omitempty"`
	GCredPresIBSZFM *GCredPresIBSZFM `json:"gCredPresIBSZFM,omitempty"`
}

// GIBSCBS é o cálculo do IBS e da CBS.
type GIBSCBS struct {
	VBC            float64         `json:"vBC"`
	GIBSUF         GIBSUF          `json:"gIBSUF"`
	GIBSMun        GIBSMun         `json:"gIBSMun"`
	VIBS           float64         `json:"vIBS"`
	GCBS           GCBS            `json:"gCBS"`
	GTribRegular   *GTribRegular   `json:"gTribRegular,omitempty"`
	GTribCompraGov *GTribCompraGov `json:"gTribCompraGov,omitempty"`
}

// GDif é o diferimento.
type GDif struct {
	PDif float64 `json:"pDif"`
	VDif float64 `json:"vDif"`
}

// GDevTrib é a devolução de tributos.
type GDevTrib struct {
	PDevTrib float64 `json:"pDevTrib,omitempty"`
	VDevTrib float64 `json:"vDevTrib"`
}

// GRed é a redução de alíquota.
type GRed struct {
	PRedAliq  float64 `json:"pRedAliq"`
	PAliqEfet float64 `json:"pAliqEfet"`
}

// GIBSUF é o IBS da UF.
type GIBSUF struct {
	PIBSUF   float64   `json:"pIBSUF"`
	GDif     *GDif     `json:"gDif,omitempty"`
	GDevTrib *GDevTrib `json:"gDevTrib,omitempty"`
	GRed     *GRed     `json:"gRed,omitempty"`
	VIBSUF   float64   `json:"vIBSUF"`
}

// GIBSMun é o IBS do município.
type GIBSMun struct {
	PIBSMun  float64   `json:"pIBSMun"`
	GDif     *GDif     `json:"gDif,omitempty"`
	GDevTrib *GDevTrib `json:"gDevTrib,omitempty"`
	GRed     *GRed     `json:"gRed,omitempty"`
	VIBSMun  float64   `json:"vIBSMun"`
}

// GCBS é a CBS.
type GCBS struct {
	PCBS       float64     `json:"pCBS"`
	GDif       *GDif       `json:"gDif,omitempty"`
	GDevTrib   *GDevTrib   `json:"gDevTrib,omitempty"`
	GRed       *GRed       `json:"gRed,omitempty"`
	GALCZFMCBS *GALCZFMCBS `json:"gALCZFMCBS,omitempty"`
	VCBS       float64     `json:"vCBS"`
}

// GALCZFMCBS é a operação em área de livre comércio ou na Zona Franca de Manaus.
type GALCZFMCBS struct {
	TpALCZFMCBS     int     `json:"tpALCZFMCBS"`
	NProcSuframa    string  `json:"nProcSuframa,omitempty"`
	PAliqEfetRegCBS float64 `json:"pAliqEfetRegCBS"`
	VTribRegCBS     float64 `json:"vTribRegCBS"`
}

// GTribRegular é a tributação regular, informada quando a operação depende de
// condição resolutória.
type GTribRegular struct {
	CSTReg             string  `json:"CSTReg"`
	CClassTribReg      string  `json:"cClassTribReg"`
	PAliqEfetRegIBSUF  float64 `json:"pAliqEfetRegIBSUF"`
	VTribRegIBSUF      float64 `json:"vTribRegIBSUF"`
	PAliqEfetRegIBSMun float64 `json:"pAliqEfetRegIBSMun"`
	VTribRegIBSMun     float64 `json:"vTribRegIBSMun"`
	PAliqEfetRegCBS    float64 `json:"pAliqEfetRegCBS"`
	VTribRegCBS        float64 `json:"vTribRegCBS"`
}

// GTribCompraGov é a composição do IBS e da CBS em compra governamental.
type GTribCompraGov struct {
	PAliqIBSUF  float64 `json:"pAliqIBSUF"`
	VTribIBSUF  float64 `json:"vTribIBSUF"`
	PAliqIBSMun float64 `json:"pAliqIBSMun"`
	VTribIBSMun float64 `json:"vTribIBSMun"`
	PAliqCBS    float64 `json:"pAliqCBS"`
	VTribCBS    float64 `json:"vTribCBS"`
}

// GIBSCBSMono é a tributação monofásica (combustíveis): ad rem ou ad valorem,
// separadamente para o IBS e para a CBS.
type GIBSCBSMono struct {
	GIBSMonoAdRem     *GMonoIBSAdRem     `json:"gIBSMonoAdRem,omitempty"`
	GIBSMonoAdValorem *GMonoIBSAdValorem `json:"gIBSMonoAdValorem,omitempty"`
	GCBSMonoAdRem     *GMonoCBSAdRem     `json:"gCBSMonoAdRem,omitempty"`
	GCBSMonoAdValorem *GMonoCBSAdValorem `json:"gCBSMonoAdValorem,omitempty"`
	VTotIBSMonoItem   float64            `json:"vTotIBSMonoItem"`
	VTotCBSMonoItem   float64            `json:"vTotCBSMonoItem"`
}

// GMonoIBSAdRem é o IBS monofásico ad rem.
type GMonoIBSAdRem struct {
	GMonoPadrao    *GMonoPadraoIBSQtde `json:"gMonoPadrao,omitempty"`
	GMonoReten     *GMonoRetenIBSQtde  `json:"gMonoReten,omitempty"`
	GMonoRet       *GMonoRetIBS        `json:"gMonoRet,omitempty"`
	GpBioDiferenca *GpBioDiferencaIBS  `json:"gpBioDiferenca,omitempty"`
}

// GMonoIBSAdValorem é o IBS monofásico ad valorem.
type GMonoIBSAdValorem struct {
	GMonoPadrao    *GMonoPadraoIBSAliq `json:"gMonoPadrao,omitempty"`
	GMonoReten     *GMonoRetenAliq     `json:"gMonoReten,omitempty"`
	GMonoRet       *GMonoRetIBS        `json:"gMonoRet,omitempty"`
	GpBioDiferenca *GpBioDiferencaIBS  `json:"gpBioDiferenca,omitempty"`
}

// GMonoCBSAdRem é a CBS monofásica ad rem.
type GMonoCBSAdRem struct {
	GMonoPadrao    *GMonoPadraoCBSQtde `json:"gMonoPadrao,omitempty"`
	GMonoReten     *GMonoRetenCBSQtde  `json:"gMonoReten,omitempty"`
	GMonoRet       *GMonoRetCBS        `json:"gMonoRet,omitempty"`
	GpBioDiferenca *GpBioDiferencaCBS  `json:"gpBioDiferenca,omitempty"`
}

// GMonoCBSAdValorem é a CBS monofásica ad valorem.
type GMonoCBSAdValorem struct {
	GMonoPadrao    *GMonoPadraoCBSAliq `json:"gMonoPadrao,omitempty"`
	GMonoReten     *GMonoRetenCBSAliq  `json:"gMonoReten,omitempty"`
	GMonoRet       *GMonoRetCBS        `json:"gMonoRet,omitempty"`
	GpBioDiferenca *GpBioDiferencaCBS  `json:"gpBioDiferenca,omitempty"`
}

// GMonoPadraoIBSQtde é a monofasia padrão do IBS por quantidade.
type GMonoPadraoIBSQtde struct {
	QBCMono  float64 `json:"qBCMono"`
	AdRemIBS float64 `json:"adRemIBS"`
	VIBSMono float64 `json:"vIBSMono"`
}

// GMonoRetenIBSQtde é a monofasia sujeita a retenção do IBS por quantidade.
type GMonoRetenIBSQtde struct {
	QBCMonoReten  float64 `json:"qBCMonoReten"`
	AdRemIBSReten float64 `json:"adRemIBSReten"`
	VIBSMonoReten float64 `json:"vIBSMonoReten"`
}

// GMonoPadraoIBSAliq é a monofasia padrão do IBS por alíquota.
type GMonoPadraoIBSAliq struct {
	VBCMono      float64 `json:"vBCMono"`
	PAliqMonoUF  float64 `json:"pAliqMonoUF"`
	VIBSMonoUF   float64 `json:"vIBSMonoUF"`
	PAliqMonoMun float64 `json:"pAliqMonoMun"`
	VIBSMonoMun  float64 `json:"vIBSMonoMun"`
	VIBSMono     float64 `json:"vIBSMono"`
}

// GMonoRetenAliq é a monofasia sujeita a retenção do IBS por alíquota.
type GMonoRetenAliq struct {
	VBCMonoReten   float64 `json:"vBCMonoReten"`
	PAliqMonoReten float64 `json:"pAliqMonoReten"`
	VIBSMonoReten  float64 `json:"vIBSMonoReten"`
}

// GMonoRetIBS é o IBS monofásico retido anteriormente.
type GMonoRetIBS struct {
	VIBSMonoRet float64 `json:"vIBSMonoRet"`
}

// GpBioDiferencaIBS é a diferença do IBS pelo percentual de biocombustível.
type GpBioDiferencaIBS struct {
	QBCBioComb    float64 `json:"qBCBioComb"`
	VIBSDiferenca float64 `json:"vIBSDiferenca"`
}

// GMonoPadraoCBSQtde é a monofasia padrão da CBS por quantidade.
type GMonoPadraoCBSQtde struct {
	QBCMono  float64 `json:"qBCMono"`
	AdRemCBS float64 `json:"adRemCBS"`
	VCBSMono float64 `json:"vCBSMono"`
}

// GMonoRetenCBSQtde é a monofasia sujeita a retenção da CBS por quantidade.
type GMonoRetenCBSQtde struct {
	QBCMonoReten  float64 `json:"qBCMonoReten"`
	AdRemCBSReten float64 `json:"adRemCBSReten"`
	VCBSMonoReten float64 `json:"vCBSMonoReten"`
}

// GMonoPadraoCBSAliq é a monofasia padrão da CBS por alíquota.
type GMonoPadraoCBSAliq struct {
	VBCMono      float64 `json:"vBCMono"`
	PAliqMonoCBS float64 `json:"pAliqMonoCBS"`
	VCBSMono     float64 `json:"vCBSMono"`
}

// GMonoRetenCBSAliq é a monofasia sujeita a retenção da CBS por alíquota.
type GMonoRetenCBSAliq struct {
	VBCMonoReten   float64 `json:"vBCMonoReten"`
	PAliqMonoReten float64 `json:"pAliqMonoReten"`
	VCBSMonoReten  float64 `json:"vCBSMonoReten"`
}

// GMonoRetCBS é a CBS monofásica retida anteriormente.
type GMonoRetCBS struct {
	VCBSMonoRet float64 `json:"vCBSMonoRet"`
}

// GpBioDiferencaCBS é a diferença da CBS pelo percentual de biocombustível.
type GpBioDiferencaCBS struct {
	QBCBioComb    float64 `json:"qBCBioComb"`
	VCBSDiferenca float64 `json:"vCBSDiferenca"`
}

// GTransfCred é a transferência de crédito (CST 800).
type GTransfCred struct {
	VIBS float64 `json:"vIBS"`
	VCBS float64 `json:"vCBS"`
}

// GAjusteCompet é o ajuste de competência (CST 811).
type GAjusteCompet struct {
	CompetApur string  `json:"competApur"` // AAAA-MM
	VIBS       float64 `json:"vIBS"`
	VCBS       float64 `json:"vCBS"`
}

// GEstornoCred é o estorno de crédito.
type GEstornoCred struct {
	VIBSEstCred float64 `json:"vIBSEstCred"`
	VCBSEstCred float64 `json:"vCBSEstCred"`
}

// GCredPresOper é o crédito presumido da operação.
type GCredPresOper struct {
	VBCCredPres  float64    `json:"vBCCredPres"`
	CCredPres    string     `json:"cCredPres"`
	GIBSCredPres *GCredPres `json:"gIBSCredPres,omitempty"`
	GCBSCredPres *GCredPres `json:"gCBSCredPres,omitempty"`
}

// GCredPres é o crédito presumido de um dos dois tributos: vCredPres ou,
// sob condição suspensiva, vCredPresCondSus.
type GCredPres struct {
	PCredPres        float64 `json:"pCredPres"`
	VCredPres        float64 `json:"vCredPres,omitempty"`
	VCredPresCondSus float64 `json:"vCredPresCondSus,omitempty"`
}

// GCredPresIBSZFM é o crédito presumido do IBS na Zona Franca de Manaus.
type GCredPresIBSZFM struct {
	CompetApur       string  `json:"competApur"` // AAAA-MM
	TpCredPresIBSZFM string  `json:"tpCredPresIBSZFM"`
	VCredPresIBSZFM  float64 `json:"vCredPresIBSZFM"`
}

// ImpostoDevol é o IPI devolvido.
type ImpostoDevol struct {
	PDevol float64  `json:"pDevol"`
	IPI    IPIDevol `json:"IPI"`
}

// IPIDevol é o valor do IPI devolvido.
type IPIDevol struct {
	VIPIDevol float64 `json:"vIPIDevol"`
}

// ObsItem são as observações de uso livre do item.
type ObsItem struct {
	ObsCont  *Obs `json:"obsCont,omitempty"`
	ObsFisco *Obs `json:"obsFisco,omitempty"`
}

// Obs é uma observação de uso livre: campo e texto.
type Obs struct {
	XCampo string `json:"xCampo"`
	XTexto string `json:"xTexto"`
}

// DFeReferenciado é o item de outro documento que este item referencia.
type DFeReferenciado struct {
	ChaveAcesso string `json:"chaveAcesso"`
	NItem       int    `json:"nItem,omitempty"`
}

// Total são os totais da nota. A biblioteca não recalcula: os valores
// informados vão ao XML como estão.
type Total struct {
	ICMSTot   ICMSTot    `json:"ICMSTot"`
	RetTrib   *RetTrib   `json:"retTrib,omitempty"`
	ISTot     *ISTot     `json:"ISTot,omitempty"`
	IBSCBSTot *IBSCBSTot `json:"IBSCBSTot,omitempty"`
	VNFTot    float64    `json:"vNFTot,omitempty"` // total com IBS, CBS e IS
}

// ICMSTot são os totais do ICMS e da nota.
type ICMSTot struct {
	VBC            float64 `json:"vBC"`
	VICMS          float64 `json:"vICMS"`
	VICMSDeson     float64 `json:"vICMSDeson"`
	VFCPUFDest     float64 `json:"vFCPUFDest,omitempty"`
	VICMSUFDest    float64 `json:"vICMSUFDest,omitempty"`
	VICMSUFRemet   float64 `json:"vICMSUFRemet,omitempty"`
	VFCP           float64 `json:"vFCP"`
	VBCST          float64 `json:"vBCST"`
	VST            float64 `json:"vST"`
	VFCPST         float64 `json:"vFCPST"`
	VFCPSTRet      float64 `json:"vFCPSTRet"`
	QBCMono        float64 `json:"qBCMono,omitempty"`
	VICMSMono      float64 `json:"vICMSMono,omitempty"`
	QBCMonoReten   float64 `json:"qBCMonoReten,omitempty"`
	VICMSMonoReten float64 `json:"vICMSMonoReten,omitempty"`
	QBCMonoRet     float64 `json:"qBCMonoRet,omitempty"`
	VICMSMonoRet   float64 `json:"vICMSMonoRet,omitempty"`
	VProd          float64 `json:"vProd"`
	VFrete         float64 `json:"vFrete"`
	VSeg           float64 `json:"vSeg"`
	VDesc          float64 `json:"vDesc"`
	VII            float64 `json:"vII"`
	VIPI           float64 `json:"vIPI"`
	VIPIDevol      float64 `json:"vIPIDevol"`
	VPIS           float64 `json:"vPIS"`
	VCOFINS        float64 `json:"vCOFINS"`
	VOutro         float64 `json:"vOutro"`
	VNF            float64 `json:"vNF"`
	VTotTrib       float64 `json:"vTotTrib,omitempty"`
}

// RetTrib são os tributos retidos.
type RetTrib struct {
	VRetPIS    float64 `json:"vRetPIS,omitempty"`
	VRetCOFINS float64 `json:"vRetCOFINS,omitempty"`
	VRetCSLL   float64 `json:"vRetCSLL,omitempty"`
	VBCIRRF    float64 `json:"vBCIRRF,omitempty"`
	VIRRF      float64 `json:"vIRRF,omitempty"`
	VBCRetPrev float64 `json:"vBCRetPrev,omitempty"`
	VRetPrev   float64 `json:"vRetPrev,omitempty"`
}

// ISTot é o total do Imposto Seletivo.
type ISTot struct {
	VIS float64 `json:"vIS"`
}

// IBSCBSTot são os totais do IBS e da CBS.
type IBSCBSTot struct {
	VBCIBSCBS    float64          `json:"vBCIBSCBS"`
	GIBS         *GIBSTot         `json:"gIBS,omitempty"`
	GCBS         *GCBSTot         `json:"gCBS,omitempty"`
	GMono        *GMonoTot        `json:"gMono,omitempty"`
	GEstornoCred *GEstornoCredTot `json:"gEstornoCred,omitempty"`
}

// GIBSTot é o total do IBS.
type GIBSTot struct {
	GIBSUF           GIBSUFTot  `json:"gIBSUF"`
	GIBSMun          GIBSMunTot `json:"gIBSMun"`
	VIBS             float64    `json:"vIBS"`
	VCredPres        float64    `json:"vCredPres"`
	VCredPresCondSus float64    `json:"vCredPresCondSus"`
}

// GIBSUFTot é o total do IBS da UF.
type GIBSUFTot struct {
	VDif     float64 `json:"vDif"`
	VDevTrib float64 `json:"vDevTrib"`
	VIBSUF   float64 `json:"vIBSUF"`
}

// GIBSMunTot é o total do IBS do município.
type GIBSMunTot struct {
	VDif     float64 `json:"vDif"`
	VDevTrib float64 `json:"vDevTrib"`
	VIBSMun  float64 `json:"vIBSMun"`
}

// GCBSTot é o total da CBS.
type GCBSTot struct {
	VDif             float64 `json:"vDif"`
	VDevTrib         float64 `json:"vDevTrib"`
	VCBS             float64 `json:"vCBS"`
	VCredPres        float64 `json:"vCredPres"`
	VCredPresCondSus float64 `json:"vCredPresCondSus"`
}

// GMonoTot é o total da monofasia.
type GMonoTot struct {
	VIBSMono      float64 `json:"vIBSMono"`
	VCBSMono      float64 `json:"vCBSMono"`
	VIBSMonoReten float64 `json:"vIBSMonoReten"`
	VCBSMonoReten float64 `json:"vCBSMonoReten"`
	VIBSMonoRet   float64 `json:"vIBSMonoRet"`
	VCBSMonoRet   float64 `json:"vCBSMonoRet"`
}

// GEstornoCredTot é o total do estorno de crédito.
type GEstornoCredTot struct {
	VIBSEstCred float64 `json:"vIBSEstCred"`
	VCBSEstCred float64 `json:"vCBSEstCred"`
}

// Transp é o transporte.
type Transp struct {
	ModFrete   int         `json:"modFrete"` // 0=remetente (CIF), 1=destinatário (FOB), 2=terceiros, 3=próprio remetente, 4=próprio destinatário, 9=sem frete
	Transporta *Transporta `json:"transporta,omitempty"`
	RetTransp  *RetTransp  `json:"retTransp,omitempty"`
	VeicTransp *Veiculo    `json:"veicTransp,omitempty"`
	Reboque    []Veiculo   `json:"reboque,omitempty"`
	Vagao      string      `json:"vagao,omitempty"`
	Balsa      string      `json:"balsa,omitempty"`
	Vol        []Vol       `json:"vol,omitempty"`
}

// Transporta é o transportador: um CNPJ ou um CPF.
type Transporta struct {
	CNPJ   string `json:"CNPJ,omitempty"`
	CPF    string `json:"CPF,omitempty"`
	XNome  string `json:"xNome,omitempty"`
	IE     string `json:"IE,omitempty"`
	XEnder string `json:"xEnder,omitempty"`
	XMun   string `json:"xMun,omitempty"`
	UF     string `json:"UF,omitempty"`
}

// RetTransp é a retenção do ICMS do transporte.
type RetTransp struct {
	VServ    float64 `json:"vServ"`
	VBCRet   float64 `json:"vBCRet"`
	PICMSRet float64 `json:"pICMSRet"`
	VICMSRet float64 `json:"vICMSRet"`
	CFOP     string  `json:"CFOP"`
	CMunFG   string  `json:"cMunFG"`
}

// Veiculo é o veículo de transporte ou um reboque.
type Veiculo struct {
	Placa string `json:"placa"`
	UF    string `json:"UF,omitempty"`
	RNTC  string `json:"RNTC,omitempty"`
}

// Vol é um volume transportado.
type Vol struct {
	QVol   int      `json:"qVol,omitempty"`
	Esp    string   `json:"esp,omitempty"`
	Marca  string   `json:"marca,omitempty"`
	NVol   string   `json:"nVol,omitempty"`
	PesoL  float64  `json:"pesoL,omitempty"`
	PesoB  float64  `json:"pesoB,omitempty"`
	Lacres []string `json:"lacres,omitempty"` // números dos lacres
}

// Cobr é a cobrança: fatura e duplicatas.
type Cobr struct {
	Fat *Fat  `json:"fat,omitempty"`
	Dup []Dup `json:"dup,omitempty"`
}

// Fat é a fatura.
type Fat struct {
	NFat  string  `json:"nFat,omitempty"`
	VOrig float64 `json:"vOrig,omitempty"`
	VDesc float64 `json:"vDesc,omitempty"`
	VLiq  float64 `json:"vLiq,omitempty"`
}

// Dup é uma duplicata.
type Dup struct {
	NDup  string  `json:"nDup"`
	DVenc string  `json:"dVenc" fmt:"data"`
	VDup  float64 `json:"vDup"`
}

// Pag são as formas de pagamento e o troco.
type Pag struct {
	DetPag []DetPag `json:"detPag"`
	VTroco float64  `json:"vTroco,omitempty"`
}

// DetPag é uma forma de pagamento.
type DetPag struct {
	IndPag  *int    `json:"indPag,omitempty"` // 0=à vista, 1=a prazo
	TPag    string  `json:"tPag"`
	XPag    string  `json:"xPag,omitempty"`
	VPag    float64 `json:"vPag"`
	DPag    string  `json:"dPag,omitempty" fmt:"data"`
	CNPJPag string  `json:"CNPJPag,omitempty"`
	UFPag   string  `json:"UFPag,omitempty"`
	Card    *Card   `json:"card,omitempty"`
}

// Card é o cartão, PIX ou outro meio eletrônico.
type Card struct {
	TpIntegra int    `json:"tpIntegra"` // 1=integrado à automação, 2=não integrado
	CNPJ      string `json:"CNPJ,omitempty"`
	TBand     string `json:"tBand,omitempty"`
	CAut      string `json:"cAut,omitempty"`
	CNPJReceb string `json:"CNPJReceb,omitempty"`
	IDTermPag string `json:"idTermPag,omitempty"`
}

// InfIntermed é o intermediador (marketplace) da transação.
type InfIntermed struct {
	CNPJ         string `json:"CNPJ"`
	IDCadIntTran string `json:"idCadIntTran"`
}

// InfAdic são as informações adicionais.
type InfAdic struct {
	InfAdFisco string    `json:"infAdFisco,omitempty"`
	InfCpl     string    `json:"infCpl,omitempty"`
	ObsCont    []Obs     `json:"obsCont,omitempty"`
	ObsFisco   []Obs     `json:"obsFisco,omitempty"`
	ProcRef    []ProcRef `json:"procRef,omitempty"`
}

// ProcRef é um processo ou ato concessório referenciado.
type ProcRef struct {
	NProc   string `json:"nProc"`
	IndProc int    `json:"indProc"`
	TpAto   string `json:"tpAto,omitempty"`
}

// Exporta é a exportação.
type Exporta struct {
	UFSaidaPais  string `json:"UFSaidaPais"`
	XLocExporta  string `json:"xLocExporta"`
	XLocDespacho string `json:"xLocDespacho,omitempty"`
}

// Compra são as informações de compra.
type Compra struct {
	XNEmp string `json:"xNEmp,omitempty"`
	XPed  string `json:"xPed,omitempty"`
	XCont string `json:"xCont,omitempty"`
}

// InfRespTec é o responsável técnico pelo sistema emissor.
type InfRespTec struct {
	CNPJ     string `json:"CNPJ"`
	XContato string `json:"xContato"`
	Email    string `json:"email"`
	Fone     string `json:"fone"`
}
