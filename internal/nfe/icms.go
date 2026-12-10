// Variantes do grupo ICMS do item, com os campos e as descrições do
// leiauteNFe_v4.00.xsd (PL_010i v1.02), restritos aos que a seção [ICMSnnn] do
// INI lê. Ficam de fora qBCMonoDif e adRemICMSDif (ICMS53) e o grupo
// ICMSPrevistoPagtoAntecip: a biblioteca não os lê.

package nfe

// ICMS é a escolha do grupo de tributação do item: exatamente um campo
// preenchido. O nome de cada variante é o do XSD, como no contrato da Nuvem
// Fiscal; a biblioteca escreve o grupo pelo CST (ou CSOSN) e ignora os campos
// que não são dele, por isso cada variante só tem os campos que o XSD dá a ela.
type ICMS struct {
	ICMS00    *ICMS00    `json:"ICMS00,omitempty"`
	ICMS02    *ICMS02    `json:"ICMS02,omitempty"`
	ICMS10    *ICMS10    `json:"ICMS10,omitempty"`
	ICMS15    *ICMS15    `json:"ICMS15,omitempty"`
	ICMS20    *ICMS20    `json:"ICMS20,omitempty"`
	ICMS30    *ICMS30    `json:"ICMS30,omitempty"`
	ICMS40    *ICMS40    `json:"ICMS40,omitempty"`
	ICMS51    *ICMS51    `json:"ICMS51,omitempty"`
	ICMS53    *ICMS53    `json:"ICMS53,omitempty"`
	ICMS60    *ICMS60    `json:"ICMS60,omitempty"`
	ICMS61    *ICMS61    `json:"ICMS61,omitempty"`
	ICMS70    *ICMS70    `json:"ICMS70,omitempty"`
	ICMS90    *ICMS90    `json:"ICMS90,omitempty"`
	ICMSPart  *ICMSPart  `json:"ICMSPart,omitempty"`
	ICMSST    *ICMSST    `json:"ICMSST,omitempty"`
	ICMSSN101 *ICMSSN101 `json:"ICMSSN101,omitempty"`
	ICMSSN102 *ICMSSN102 `json:"ICMSSN102,omitempty"`
	ICMSSN201 *ICMSSN201 `json:"ICMSSN201,omitempty"`
	ICMSSN202 *ICMSSN202 `json:"ICMSSN202,omitempty"`
	ICMSSN500 *ICMSSN500 `json:"ICMSSN500,omitempty"`
	ICMSSN900 *ICMSSN900 `json:"ICMSSN900,omitempty"`
}

// ICMS00 é o grupo ICMS00 do XSD.
type ICMS00 struct {
	Orig  int     `json:"orig"`            // origem da mercadoria
	CST   string  `json:"CST"`             // Tributação pelo ICMS 00 - Tributada integralmente
	ModBC int     `json:"modBC,omitempty"` // Modalidade de determinação da BC do ICMS
	VBC   float64 `json:"vBC,omitempty"`   // Valor da BC do ICMS
	PICMS float64 `json:"pICMS,omitempty"` // Alíquota do ICMS
	VICMS float64 `json:"vICMS,omitempty"` // Valor do ICMS
	PFCP  float64 `json:"pFCP,omitempty"`  // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP  float64 `json:"vFCP,omitempty"`  // Valor do ICMS relativo ao Fundo de Combate à Pobreza
}

func (v *ICMS00) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:  v.Orig,
		CST:   v.CST,
		ModBC: v.ModBC,
		VBC:   v.VBC,
		PICMS: v.PICMS,
		VICMS: v.VICMS,
		PFCP:  v.PFCP,
		VFCP:  v.VFCP,
	}, true
}

// ICMS02 é o grupo ICMS02 do XSD.
type ICMS02 struct {
	Orig      int     `json:"orig"`                // origem da mercadoria
	CST       string  `json:"CST"`                 // Tributação pelo ICMS 02= Tributação monofásica própria sobre combustíveis;
	QBCMono   float64 `json:"qBCMono,omitempty"`   // Quantidade tributada
	AdRemICMS float64 `json:"adRemICMS,omitempty"` // Alíquota ad rem do imposto
	VICMSMono float64 `json:"vICMSMono,omitempty"` // Valor do ICMS própri
}

func (v *ICMS02) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:      v.Orig,
		CST:       v.CST,
		QBCMono:   v.QBCMono,
		AdRemICMS: v.AdRemICMS,
		VICMSMono: v.VICMSMono,
	}, true
}

// ICMS10 é o grupo ICMS10 do XSD.
type ICMS10 struct {
	Orig         int     `json:"orig"`                   // origem da mercadoria
	CST          string  `json:"CST"`                    // 10 - Tributada e com cobrança do ICMS por substituição tributária
	ModBC        int     `json:"modBC,omitempty"`        // Modalidade de determinação da BC do ICMS
	VBC          float64 `json:"vBC,omitempty"`          // Valor da BC do ICMS
	PICMS        float64 `json:"pICMS,omitempty"`        // Alíquota do ICMS
	VICMS        float64 `json:"vICMS,omitempty"`        // Valor do ICMS
	VBCFCP       float64 `json:"vBCFCP,omitempty"`       // Valor da Base de cálculo do FCP
	PFCP         float64 `json:"pFCP,omitempty"`         // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP         float64 `json:"vFCP,omitempty"`         // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	ModBCST      int     `json:"modBCST,omitempty"`      // Modalidade de determinação da BC do ICMS ST
	PMVAST       float64 `json:"pMVAST,omitempty"`       // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST     float64 `json:"pRedBCST,omitempty"`     // Percentual de redução da BC ICMS ST
	VBCST        float64 `json:"vBCST,omitempty"`        // Valor da BC do ICMS ST
	PICMSST      float64 `json:"pICMSST,omitempty"`      // Alíquota do ICMS ST
	VICMSST      float64 `json:"vICMSST,omitempty"`      // Valor do ICMS ST
	VBCFCPST     float64 `json:"vBCFCPST,omitempty"`     // Valor da Base de cálculo do FCP retido por substituicao tributaria
	PFCPST       float64 `json:"pFCPST,omitempty"`       // Percentual de FCP retido por substituição tributária
	VFCPST       float64 `json:"vFCPST,omitempty"`       // Valor do FCP retido por substituição tributária
	VICMSSTDeson float64 `json:"vICMSSTDeson,omitempty"` // Valor do ICMS-ST desonerado
	MotDesICMSST int     `json:"motDesICMSST,omitempty"` // Motivo da desoneração do ICMS-ST
}

func (v *ICMS10) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:         v.Orig,
		CST:          v.CST,
		ModBC:        v.ModBC,
		VBC:          v.VBC,
		PICMS:        v.PICMS,
		VICMS:        v.VICMS,
		VBCFCP:       v.VBCFCP,
		PFCP:         v.PFCP,
		VFCP:         v.VFCP,
		ModBCST:      v.ModBCST,
		PMVAST:       v.PMVAST,
		PRedBCST:     v.PRedBCST,
		VBCST:        v.VBCST,
		PICMSST:      v.PICMSST,
		VICMSST:      v.VICMSST,
		VBCFCPST:     v.VBCFCPST,
		PFCPST:       v.PFCPST,
		VFCPST:       v.VFCPST,
		VICMSSTDeson: v.VICMSSTDeson,
		MotDesICMSST: v.MotDesICMSST,
	}, true
}

// ICMS15 é o grupo ICMS15 do XSD.
type ICMS15 struct {
	Orig           int     `json:"orig"`                     // origem da mercadoria
	CST            string  `json:"CST"`                      // Tributação pelo ICMS 15= Tributação monofásica própria e com responsabilidade…
	QBCMono        float64 `json:"qBCMono,omitempty"`        // Quantidade tributada
	AdRemICMS      float64 `json:"adRemICMS,omitempty"`      // Alíquota ad rem do imposto
	VICMSMono      float64 `json:"vICMSMono,omitempty"`      // Valor do ICMS próprio
	QBCMonoReten   float64 `json:"qBCMonoReten,omitempty"`   // Quantidade tributada sujeita a retenção
	AdRemICMSReten float64 `json:"adRemICMSReten,omitempty"` // Alíquota ad rem do imposto com retenção
	VICMSMonoReten float64 `json:"vICMSMonoReten,omitempty"` // Valor do ICMS com retenção
	PRedAdRem      float64 `json:"pRedAdRem,omitempty"`      // Percentual de redução do valor da alíquota ad rem do ICMS
	MotRedAdRem    int     `json:"motRedAdRem,omitempty"`    // Motivo da redução do adrem 1= Transporte coletivo de passageiros; 9=Outros;
}

func (v *ICMS15) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:           v.Orig,
		CST:            v.CST,
		QBCMono:        v.QBCMono,
		AdRemICMS:      v.AdRemICMS,
		VICMSMono:      v.VICMSMono,
		QBCMonoReten:   v.QBCMonoReten,
		AdRemICMSReten: v.AdRemICMSReten,
		VICMSMonoReten: v.VICMSMonoReten,
		PRedAdRem:      v.PRedAdRem,
		MotRedAdRem:    v.MotRedAdRem,
	}, true
}

// ICMS20 é o grupo ICMS20 do XSD.
type ICMS20 struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 20 - Com redução de base de cálculo
	ModBC         int     `json:"modBC,omitempty"`         // Modalidade de determinação da BC do ICMS
	PRedBC        float64 `json:"pRedBC,omitempty"`        // Percentual de redução da BC
	VBC           float64 `json:"vBC,omitempty"`           // Valor da BC do ICMS
	PICMS         float64 `json:"pICMS,omitempty"`         // Alíquota do ICMS
	VICMS         float64 `json:"vICMS,omitempty"`         // Valor do ICMS
	VBCFCP        float64 `json:"vBCFCP,omitempty"`        // Valor da Base de cálculo do FCP
	PFCP          float64 `json:"pFCP,omitempty"`          // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP          float64 `json:"vFCP,omitempty"`          // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // Valor do ICMS de desoneração
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Motivo da desoneração do ICMS:3-Uso na agropecuária;9-Outros; 10=Deficiente…
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
}

func (v *ICMS20) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		ModBC:         v.ModBC,
		PRedBC:        v.PRedBC,
		VBC:           v.VBC,
		PICMS:         v.PICMS,
		VICMS:         v.VICMS,
		VBCFCP:        v.VBCFCP,
		PFCP:          v.PFCP,
		VFCP:          v.VFCP,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
	}, true
}

// ICMS30 é o grupo ICMS30 do XSD.
type ICMS30 struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 30 - Isenta ou não tributada e com cobrança do ICMS por…
	ModBCST       int     `json:"modBCST,omitempty"`       // Modalidade de determinação da BC do ICMS ST
	PMVAST        float64 `json:"pMVAST,omitempty"`        // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST      float64 `json:"pRedBCST,omitempty"`      // Percentual de redução da BC ICMS ST
	VBCST         float64 `json:"vBCST,omitempty"`         // Valor da BC do ICMS ST
	PICMSST       float64 `json:"pICMSST,omitempty"`       // Alíquota do ICMS ST
	VICMSST       float64 `json:"vICMSST,omitempty"`       // Valor do ICMS ST
	VBCFCPST      float64 `json:"vBCFCPST,omitempty"`      // Valor da Base de cálculo do FCP
	PFCPST        float64 `json:"pFCPST,omitempty"`        // Percentual de FCP retido por substituição tributária
	VFCPST        float64 `json:"vFCPST,omitempty"`        // Valor do FCP retido por substituição tributária
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // Valor do ICMS de desoneração
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Motivo da desoneração do ICMS:6-Utilitários Motocicleta AÁrea…
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
}

func (v *ICMS30) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		ModBCST:       v.ModBCST,
		PMVAST:        v.PMVAST,
		PRedBCST:      v.PRedBCST,
		VBCST:         v.VBCST,
		PICMSST:       v.PICMSST,
		VICMSST:       v.VICMSST,
		VBCFCPST:      v.VBCFCPST,
		PFCPST:        v.PFCPST,
		VFCPST:        v.VFCPST,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
	}, true
}

// ICMS40 é o grupo ICMS40 do XSD.
type ICMS40 struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 40 - Isenta 41 - Não tributada 50 - Suspensão 51 -…
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // O valor do ICMS será informado apenas nas operações com veículos beneficiados…
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Este campo será preenchido quando o campo anterior estiver preenchido
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
}

func (v *ICMS40) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
	}, true
}

// ICMS51 é o grupo ICMS51 do XSD.
type ICMS51 struct {
	Orig      int     `json:"orig"`                // origem da mercadoria
	CST       string  `json:"CST"`                 // Tributação pelo ICMS 51 - Tributação com Diferimento
	ModBC     int     `json:"modBC,omitempty"`     // Modalidade de determinação da BC do ICMS
	PRedBC    float64 `json:"pRedBC,omitempty"`    // Percentual de redução da BC
	CBenefRBC string  `json:"cBenefRBC,omitempty"` // Código de Benefício Fiscal na UF aplicado ao item quando houver RBC
	VBC       float64 `json:"vBC,omitempty"`       // Valor da BC do ICMS
	PICMS     float64 `json:"pICMS,omitempty"`     // Alíquota do imposto
	VICMSOp   float64 `json:"vICMSOp,omitempty"`   // Valor do ICMS da Operação
	PDif      float64 `json:"pDif,omitempty"`      // Percentual do diferemento
	VICMSDif  float64 `json:"vICMSDif,omitempty"`  // Valor do ICMS da diferido
	VICMS     float64 `json:"vICMS,omitempty"`     // Valor do ICMS
	VBCFCP    float64 `json:"vBCFCP,omitempty"`    // Valor da Base de cálculo do FCP
	PFCP      float64 `json:"pFCP,omitempty"`      // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP      float64 `json:"vFCP,omitempty"`      // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	PFCPDif   float64 `json:"pFCPDif,omitempty"`   // Percentual do diferimento do ICMS relativo ao Fundo de Combate à Pobreza
	VFCPDif   float64 `json:"vFCPDif,omitempty"`   // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	VFCPEfet  float64 `json:"vFCPEfet,omitempty"`  // Valor efetivo do ICMS relativo ao Fundo de Combate à Pobreza
}

func (v *ICMS51) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:      v.Orig,
		CST:       v.CST,
		ModBC:     v.ModBC,
		PRedBC:    v.PRedBC,
		CBenefRBC: v.CBenefRBC,
		VBC:       v.VBC,
		PICMS:     v.PICMS,
		VICMSOp:   v.VICMSOp,
		PDif:      v.PDif,
		VICMSDif:  v.VICMSDif,
		VICMS:     v.VICMS,
		VBCFCP:    v.VBCFCP,
		PFCP:      v.PFCP,
		VFCP:      v.VFCP,
		PFCPDif:   v.PFCPDif,
		VFCPDif:   v.VFCPDif,
		VFCPEfet:  v.VFCPEfet,
	}, true
}

// ICMS53 é o grupo ICMS53 do XSD.
type ICMS53 struct {
	Orig         int     `json:"orig"`                   // origem da mercadoria
	CST          string  `json:"CST"`                    // Tributação pelo ICMS 53= Tributação monofásica sobre combustíveis com…
	QBCMono      float64 `json:"qBCMono,omitempty"`      // Quantidade tributada
	AdRemICMS    float64 `json:"adRemICMS,omitempty"`    // Alíquota ad rem do imposto
	VICMSMonoOp  float64 `json:"vICMSMonoOp,omitempty"`  // Valor do ICMS da operação
	PDif         float64 `json:"pDif,omitempty"`         // Percentual do diferemento
	VICMSMonoDif float64 `json:"vICMSMonoDif,omitempty"` // Valor do ICMS diferido
	VICMSMono    float64 `json:"vICMSMono,omitempty"`    // Valor do ICMS próprio devido
}

func (v *ICMS53) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:         v.Orig,
		CST:          v.CST,
		QBCMono:      v.QBCMono,
		AdRemICMS:    v.AdRemICMS,
		VICMSMonoOp:  v.VICMSMonoOp,
		PDif:         v.PDif,
		VICMSMonoDif: v.VICMSMonoDif,
		VICMSMono:    v.VICMSMono,
	}, true
}

// ICMS60 é o grupo ICMS60 do XSD.
type ICMS60 struct {
	Orig            int     `json:"orig"`                      // origem da mercadoria
	CST             string  `json:"CST"`                       // Tributação pelo ICMS 60 - ICMS cobrado anteriormente por substituição tributária
	VBCSTRet        float64 `json:"vBCSTRet,omitempty"`        // Valor da BC do ICMS ST retido anteriormente
	PST             float64 `json:"pST,omitempty"`             // Aliquota suportada pelo consumidor final
	VICMSSubstituto float64 `json:"vICMSSubstituto,omitempty"` // Valor do ICMS Próprio do Substituto cobrado em operação anterior
	VICMSSTRet      float64 `json:"vICMSSTRet,omitempty"`      // Valor do ICMS ST retido anteriormente
	VBCFCPSTRet     float64 `json:"vBCFCPSTRet,omitempty"`     // Valor da Base de cálculo do FCP retido anteriormente por ST
	PFCPSTRet       float64 `json:"pFCPSTRet,omitempty"`       // Percentual de FCP retido anteriormente por substituição tributária
	VFCPSTRet       float64 `json:"vFCPSTRet,omitempty"`       // Valor do FCP retido por substituição tributária
	PRedBCEfet      float64 `json:"pRedBCEfet,omitempty"`      // Percentual de redução da base de cálculo efetiva
	VBCEfet         float64 `json:"vBCEfet,omitempty"`         // Valor da base de cálculo efetiva
	PICMSEfet       float64 `json:"pICMSEfet,omitempty"`       // Alíquota do ICMS efetiva
	VICMSEfet       float64 `json:"vICMSEfet,omitempty"`       // Valor do ICMS efetivo
}

func (v *ICMS60) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:            v.Orig,
		CST:             v.CST,
		VBCSTRet:        v.VBCSTRet,
		PST:             v.PST,
		VICMSSubstituto: v.VICMSSubstituto,
		VICMSSTRet:      v.VICMSSTRet,
		VBCFCPSTRet:     v.VBCFCPSTRet,
		PFCPSTRet:       v.PFCPSTRet,
		VFCPSTRet:       v.VFCPSTRet,
		PRedBCEfet:      v.PRedBCEfet,
		VBCEfet:         v.VBCEfet,
		PICMSEfet:       v.PICMSEfet,
		VICMSEfet:       v.VICMSEfet,
	}, true
}

// ICMS61 é o grupo ICMS61 do XSD.
type ICMS61 struct {
	Orig         int     `json:"orig"`                   // origem da mercadoria
	CST          string  `json:"CST"`                    // Tributação pelo ICMS 61= Tributação monofásica sobre combustíveis cobrada…
	QBCMonoRet   float64 `json:"qBCMonoRet,omitempty"`   // Quantidade tributada retida anteriormente
	AdRemICMSRet float64 `json:"adRemICMSRet,omitempty"` // Alíquota ad rem do imposto retido anteriormente
	VICMSMonoRet float64 `json:"vICMSMonoRet,omitempty"` // Valor do ICMS retido anteriormente
}

func (v *ICMS61) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:         v.Orig,
		CST:          v.CST,
		QBCMonoRet:   v.QBCMonoRet,
		AdRemICMSRet: v.AdRemICMSRet,
		VICMSMonoRet: v.VICMSMonoRet,
	}, true
}

// ICMS70 é o grupo ICMS70 do XSD.
type ICMS70 struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 70 - Com redução de base de cálculo e cobrança do ICMS por…
	ModBC         int     `json:"modBC,omitempty"`         // Modalidade de determinação da BC do ICMS
	PRedBC        float64 `json:"pRedBC,omitempty"`        // Percentual de redução da BC
	VBC           float64 `json:"vBC,omitempty"`           // Valor da BC do ICMS
	PICMS         float64 `json:"pICMS,omitempty"`         // Alíquota do ICMS
	VICMS         float64 `json:"vICMS,omitempty"`         // Valor do ICMS
	VBCFCP        float64 `json:"vBCFCP,omitempty"`        // Valor da Base de cálculo do FCP
	PFCP          float64 `json:"pFCP,omitempty"`          // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP          float64 `json:"vFCP,omitempty"`          // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	ModBCST       int     `json:"modBCST,omitempty"`       // Modalidade de determinação da BC do ICMS ST
	PMVAST        float64 `json:"pMVAST,omitempty"`        // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST      float64 `json:"pRedBCST,omitempty"`      // Percentual de redução da BC ICMS ST
	VBCST         float64 `json:"vBCST,omitempty"`         // Valor da BC do ICMS ST
	PICMSST       float64 `json:"pICMSST,omitempty"`       // Alíquota do ICMS ST
	VICMSST       float64 `json:"vICMSST,omitempty"`       // Valor do ICMS ST
	VBCFCPST      float64 `json:"vBCFCPST,omitempty"`      // Valor da Base de cálculo do FCP retido por substituição tributária
	PFCPST        float64 `json:"pFCPST,omitempty"`        // Percentual de FCP retido por substituição tributária
	VFCPST        float64 `json:"vFCPST,omitempty"`        // Valor do FCP retido por substituição tributária
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // Valor do ICMS de desoneração
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Motivo da desoneração do ICMS:3-Uso na agropecuária;9-Outros;12-Fomento…
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
	VICMSSTDeson  float64 `json:"vICMSSTDeson,omitempty"`  // Valor do ICMS-ST desonerado
	MotDesICMSST  int     `json:"motDesICMSST,omitempty"`  // Motivo da desoneração do ICMS-ST
}

func (v *ICMS70) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		ModBC:         v.ModBC,
		PRedBC:        v.PRedBC,
		VBC:           v.VBC,
		PICMS:         v.PICMS,
		VICMS:         v.VICMS,
		VBCFCP:        v.VBCFCP,
		PFCP:          v.PFCP,
		VFCP:          v.VFCP,
		ModBCST:       v.ModBCST,
		PMVAST:        v.PMVAST,
		PRedBCST:      v.PRedBCST,
		VBCST:         v.VBCST,
		PICMSST:       v.PICMSST,
		VICMSST:       v.VICMSST,
		VBCFCPST:      v.VBCFCPST,
		PFCPST:        v.PFCPST,
		VFCPST:        v.VFCPST,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
		VICMSSTDeson:  v.VICMSSTDeson,
		MotDesICMSST:  v.MotDesICMSST,
	}, true
}

// ICMS90 é o grupo ICMS90 do XSD.
type ICMS90 struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 90 - Outras
	ModBC         int     `json:"modBC,omitempty"`         // Modalidade de determinação da BC do ICMS
	VBC           float64 `json:"vBC,omitempty"`           // Valor da BC do ICMS
	PRedBC        float64 `json:"pRedBC,omitempty"`        // Percentual de redução da BC
	CBenefRBC     string  `json:"cBenefRBC,omitempty"`     // Código de Benefício Fiscal na UF aplicado ao item quando houver RBC
	PICMS         float64 `json:"pICMS,omitempty"`         // Alíquota do ICMS
	VICMSOp       float64 `json:"vICMSOp,omitempty"`       // Valor do ICMS da Operação
	PDif          float64 `json:"pDif,omitempty"`          // Percentual do diferemento
	VICMSDif      float64 `json:"vICMSDif,omitempty"`      // Valor do ICMS da diferido
	VICMS         float64 `json:"vICMS,omitempty"`         // Valor do ICMS
	VBCFCP        float64 `json:"vBCFCP,omitempty"`        // Valor da Base de cálculo do FCP
	PFCP          float64 `json:"pFCP,omitempty"`          // Percentual de ICMS relativo ao Fundo de Combate à Pobreza
	VFCP          float64 `json:"vFCP,omitempty"`          // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	PFCPDif       float64 `json:"pFCPDif,omitempty"`       // Percentual do diferimento do ICMS relativo ao Fundo de Combate à Pobreza
	VFCPDif       float64 `json:"vFCPDif,omitempty"`       // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	VFCPEfet      float64 `json:"vFCPEfet,omitempty"`      // Valor efetivo do ICMS relativo ao Fundo de Combate à Pobreza
	ModBCST       int     `json:"modBCST,omitempty"`       // Modalidade de determinação da BC do ICMS ST
	PMVAST        float64 `json:"pMVAST,omitempty"`        // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST      float64 `json:"pRedBCST,omitempty"`      // Percentual de redução da BC ICMS ST
	VBCST         float64 `json:"vBCST,omitempty"`         // Valor da BC do ICMS ST
	PICMSST       float64 `json:"pICMSST,omitempty"`       // Alíquota do ICMS ST
	VICMSST       float64 `json:"vICMSST,omitempty"`       // Valor do ICMS ST
	VBCFCPST      float64 `json:"vBCFCPST,omitempty"`      // Valor da Base de cálculo do FCP
	PFCPST        float64 `json:"pFCPST,omitempty"`        // Percentual de FCP retido por substituição tributária
	VFCPST        float64 `json:"vFCPST,omitempty"`        // Valor do FCP retido por substituição tributária
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // Valor do ICMS de desoneração
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Motivo da desoneração do ICMS:3-Uso na agropecuária;9-Outros;12-Fomento…
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
	VICMSSTDeson  float64 `json:"vICMSSTDeson,omitempty"`  // Valor do ICMS-ST desonerado
	MotDesICMSST  int     `json:"motDesICMSST,omitempty"`  // Motivo da desoneração do ICMS-ST
}

func (v *ICMS90) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		ModBC:         v.ModBC,
		VBC:           v.VBC,
		PRedBC:        v.PRedBC,
		CBenefRBC:     v.CBenefRBC,
		PICMS:         v.PICMS,
		VICMSOp:       v.VICMSOp,
		PDif:          v.PDif,
		VICMSDif:      v.VICMSDif,
		VICMS:         v.VICMS,
		VBCFCP:        v.VBCFCP,
		PFCP:          v.PFCP,
		VFCP:          v.VFCP,
		PFCPDif:       v.PFCPDif,
		VFCPDif:       v.VFCPDif,
		VFCPEfet:      v.VFCPEfet,
		ModBCST:       v.ModBCST,
		PMVAST:        v.PMVAST,
		PRedBCST:      v.PRedBCST,
		VBCST:         v.VBCST,
		PICMSST:       v.PICMSST,
		VICMSST:       v.VICMSST,
		VBCFCPST:      v.VBCFCPST,
		PFCPST:        v.PFCPST,
		VFCPST:        v.VFCPST,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
		VICMSSTDeson:  v.VICMSSTDeson,
		MotDesICMSST:  v.MotDesICMSST,
	}, true
}

// ICMSPart é o grupo ICMSPart do XSD.
type ICMSPart struct {
	Orig          int     `json:"orig"`                    // origem da mercadoria
	CST           string  `json:"CST"`                     // Tributação pelo ICMS 10 - Tributada e com cobrança do ICMS por substituição…
	ModBC         int     `json:"modBC,omitempty"`         // Modalidade de determinação da BC do ICMS
	VBC           float64 `json:"vBC,omitempty"`           // Valor da BC do ICMS
	PRedBC        float64 `json:"pRedBC,omitempty"`        // Percentual de redução da BC
	PICMS         float64 `json:"pICMS,omitempty"`         // Alíquota do ICMS
	VICMS         float64 `json:"vICMS,omitempty"`         // Valor do ICMS
	ModBCST       int     `json:"modBCST,omitempty"`       // Modalidade de determinação da BC do ICMS ST
	PMVAST        float64 `json:"pMVAST,omitempty"`        // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST      float64 `json:"pRedBCST,omitempty"`      // Percentual de redução da BC ICMS ST
	VBCST         float64 `json:"vBCST,omitempty"`         // Valor da BC do ICMS ST
	PICMSST       float64 `json:"pICMSST,omitempty"`       // Alíquota do ICMS ST
	VICMSST       float64 `json:"vICMSST,omitempty"`       // Valor do ICMS ST
	VBCFCPST      float64 `json:"vBCFCPST,omitempty"`      // Valor da Base de cálculo do FCP retido por substituicao tributaria
	PFCPST        float64 `json:"pFCPST,omitempty"`        // Percentual de FCP retido por substituição tributária
	VFCPST        float64 `json:"vFCPST,omitempty"`        // Valor do FCP retido por substituição tributária
	PBCOp         float64 `json:"pBCOp,omitempty"`         // Percentual para determinação do valor da Base de Cálculo da operação própria
	UFST          string  `json:"UFST,omitempty"`          // Sigla da UF para qual é devido o ICMS ST da operação
	VICMSDeson    float64 `json:"vICMSDeson,omitempty"`    // Valor do ICMS de desoneração
	MotDesICMS    int     `json:"motDesICMS,omitempty"`    // Motivo da desoneração do ICMS:9-Outros;10=Deficiente Condutor
	IndDeduzDeson *int    `json:"indDeduzDeson,omitempty"` // Indica se o valor do ICMS desonerado
}

func (v *ICMSPart) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:          v.Orig,
		CST:           v.CST,
		ModBC:         v.ModBC,
		VBC:           v.VBC,
		PRedBC:        v.PRedBC,
		PICMS:         v.PICMS,
		VICMS:         v.VICMS,
		ModBCST:       v.ModBCST,
		PMVAST:        v.PMVAST,
		PRedBCST:      v.PRedBCST,
		VBCST:         v.VBCST,
		PICMSST:       v.PICMSST,
		VICMSST:       v.VICMSST,
		VBCFCPST:      v.VBCFCPST,
		PFCPST:        v.PFCPST,
		VFCPST:        v.VFCPST,
		PBCOp:         v.PBCOp,
		UFST:          v.UFST,
		VICMSDeson:    v.VICMSDeson,
		MotDesICMS:    v.MotDesICMS,
		IndDeduzDeson: v.IndDeduzDeson,
	}, true
}

// ICMSST é o grupo ICMSST do XSD.
type ICMSST struct {
	Orig            int     `json:"orig"`                      // origem da mercadoria
	CST             string  `json:"CST"`                       // Tributação pelo ICMS 41-Não Tributado
	VBCSTRet        float64 `json:"vBCSTRet,omitempty"`        // Informar o valor da BC do ICMS ST retido na UF remetente
	PST             float64 `json:"pST,omitempty"`             // Aliquota suportada pelo consumidor final
	VICMSSubstituto float64 `json:"vICMSSubstituto,omitempty"` // Valor do ICMS Próprio do Substituto cobrado em operação anterior
	VICMSSTRet      float64 `json:"vICMSSTRet,omitempty"`      // Informar o valor do ICMS ST retido na UF remetente
	VBCFCPSTRet     float64 `json:"vBCFCPSTRet,omitempty"`     // Informar o valor da Base de Cálculo do FCP retido anteriormente por ST
	PFCPSTRet       float64 `json:"pFCPSTRet,omitempty"`       // Percentual relativo ao Fundo de Combate à Pobreza
	VFCPSTRet       float64 `json:"vFCPSTRet,omitempty"`       // Valor do ICMS relativo ao Fundo de Combate à Pobreza
	VBCSTDest       float64 `json:"vBCSTDest,omitempty"`       // Informar o valor da BC do ICMS ST da UF destino
	VICMSSTDest     float64 `json:"vICMSSTDest,omitempty"`     // Informar o valor da BC do ICMS ST da UF destino
	PRedBCEfet      float64 `json:"pRedBCEfet,omitempty"`      // Percentual de redução da base de cálculo efetiva
	VBCEfet         float64 `json:"vBCEfet,omitempty"`         // Valor da base de cálculo efetiva
	PICMSEfet       float64 `json:"pICMSEfet,omitempty"`       // Alíquota do ICMS efetivo
	VICMSEfet       float64 `json:"vICMSEfet,omitempty"`       // Valor do ICMS efetivo
}

func (v *ICMSST) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:            v.Orig,
		CST:             v.CST,
		VBCSTRet:        v.VBCSTRet,
		PST:             v.PST,
		VICMSSubstituto: v.VICMSSubstituto,
		VICMSSTRet:      v.VICMSSTRet,
		VBCFCPSTRet:     v.VBCFCPSTRet,
		PFCPSTRet:       v.PFCPSTRet,
		VFCPSTRet:       v.VFCPSTRet,
		VBCSTDest:       v.VBCSTDest,
		VICMSSTDest:     v.VICMSSTDest,
		PRedBCEfet:      v.PRedBCEfet,
		VBCEfet:         v.VBCEfet,
		PICMSEfet:       v.PICMSEfet,
		VICMSEfet:       v.VICMSEfet,
	}, true
}

// ICMSSN101 é o grupo ICMSSN101 do XSD.
type ICMSSN101 struct {
	Orig        int     `json:"orig"`                  // origem da mercadoria
	CSOSN       string  `json:"CSOSN"`                 // 101- Tributada pelo Simples Nacional com permissão de crédito
	PCredSN     float64 `json:"pCredSN,omitempty"`     // Alíquota aplicável de cálculo do crédito
	VCredICMSSN float64 `json:"vCredICMSSN,omitempty"` // Valor crédito do ICMS que pode ser aproveitado nos termos do art
}

func (v *ICMSSN101) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:        v.Orig,
		CSOSN:       v.CSOSN,
		PCredSN:     v.PCredSN,
		VCredICMSSN: v.VCredICMSSN,
	}, true
}

// ICMSSN102 é o grupo ICMSSN102 do XSD.
type ICMSSN102 struct {
	Orig  int    `json:"orig"`  // origem da mercadoria
	CSOSN string `json:"CSOSN"` // 102- Tributada pelo Simples Nacional sem permissão de crédito
}

func (v *ICMSSN102) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:  v.Orig,
		CSOSN: v.CSOSN,
	}, true
}

// ICMSSN201 é o grupo ICMSSN201 do XSD.
type ICMSSN201 struct {
	Orig        int     `json:"orig"`                  // Origem da mercadoria
	CSOSN       string  `json:"CSOSN"`                 // 201- Tributada pelo Simples Nacional com permissão de crédito e com cobrança do…
	ModBCST     int     `json:"modBCST,omitempty"`     // Modalidade de determinação da BC do ICMS ST
	PMVAST      float64 `json:"pMVAST,omitempty"`      // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST    float64 `json:"pRedBCST,omitempty"`    // Percentual de redução da BC ICMS ST
	VBCST       float64 `json:"vBCST,omitempty"`       // Valor da BC do ICMS ST
	PICMSST     float64 `json:"pICMSST,omitempty"`     // Alíquota do ICMS ST
	VICMSST     float64 `json:"vICMSST,omitempty"`     // Valor do ICMS ST
	VBCFCPST    float64 `json:"vBCFCPST,omitempty"`    // Valor da Base de cálculo do FCP
	PFCPST      float64 `json:"pFCPST,omitempty"`      // Percentual de FCP retido por substituição tributária
	VFCPST      float64 `json:"vFCPST,omitempty"`      // Valor do FCP retido por substituição tributária
	PCredSN     float64 `json:"pCredSN,omitempty"`     // Alíquota aplicável de cálculo do crédito
	VCredICMSSN float64 `json:"vCredICMSSN,omitempty"` // Valor crédito do ICMS que pode ser aproveitado nos termos do art
}

func (v *ICMSSN201) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:        v.Orig,
		CSOSN:       v.CSOSN,
		ModBCST:     v.ModBCST,
		PMVAST:      v.PMVAST,
		PRedBCST:    v.PRedBCST,
		VBCST:       v.VBCST,
		PICMSST:     v.PICMSST,
		VICMSST:     v.VICMSST,
		VBCFCPST:    v.VBCFCPST,
		PFCPST:      v.PFCPST,
		VFCPST:      v.VFCPST,
		PCredSN:     v.PCredSN,
		VCredICMSSN: v.VCredICMSSN,
	}, true
}

// ICMSSN202 é o grupo ICMSSN202 do XSD.
type ICMSSN202 struct {
	Orig     int     `json:"orig"`               // Origem da mercadoria
	CSOSN    string  `json:"CSOSN"`              // 202- Tributada pelo Simples Nacional sem permissão de crédito e com cobrança do…
	ModBCST  int     `json:"modBCST,omitempty"`  // Modalidade de determinação da BC do ICMS ST
	PMVAST   float64 `json:"pMVAST,omitempty"`   // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST float64 `json:"pRedBCST,omitempty"` // Percentual de redução da BC ICMS ST
	VBCST    float64 `json:"vBCST,omitempty"`    // Valor da BC do ICMS ST
	PICMSST  float64 `json:"pICMSST,omitempty"`  // Alíquota do ICMS ST
	VICMSST  float64 `json:"vICMSST,omitempty"`  // Valor do ICMS ST
	VBCFCPST float64 `json:"vBCFCPST,omitempty"` // Valor da Base de cálculo do FCP
	PFCPST   float64 `json:"pFCPST,omitempty"`   // Percentual de FCP retido por substituição tributária
	VFCPST   float64 `json:"vFCPST,omitempty"`   // Valor do FCP retido por substituição tributária
}

func (v *ICMSSN202) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:     v.Orig,
		CSOSN:    v.CSOSN,
		ModBCST:  v.ModBCST,
		PMVAST:   v.PMVAST,
		PRedBCST: v.PRedBCST,
		VBCST:    v.VBCST,
		PICMSST:  v.PICMSST,
		VICMSST:  v.VICMSST,
		VBCFCPST: v.VBCFCPST,
		PFCPST:   v.PFCPST,
		VFCPST:   v.VFCPST,
	}, true
}

// ICMSSN500 é o grupo ICMSSN500 do XSD.
type ICMSSN500 struct {
	Orig            int     `json:"orig"`                      // origem da mercadoria
	CSOSN           string  `json:"CSOSN"`                     // 500 – ICMS cobrado anterirmente por substituição tributária
	VBCSTRet        float64 `json:"vBCSTRet,omitempty"`        // Valor da BC do ICMS ST retido anteriormente
	PST             float64 `json:"pST,omitempty"`             // Aliquota suportada pelo consumidor final
	VICMSSubstituto float64 `json:"vICMSSubstituto,omitempty"` // Valor do ICMS próprio do substituto
	VICMSSTRet      float64 `json:"vICMSSTRet,omitempty"`      // Valor do ICMS ST retido anteriormente
	VBCFCPSTRet     float64 `json:"vBCFCPSTRet,omitempty"`     // Valor da Base de cálculo do FCP retido anteriormente
	PFCPSTRet       float64 `json:"pFCPSTRet,omitempty"`       // Percentual de FCP retido anteriormente por substituição tributária
	VFCPSTRet       float64 `json:"vFCPSTRet,omitempty"`       // Valor do FCP retido por substituição tributária
	PRedBCEfet      float64 `json:"pRedBCEfet,omitempty"`      // Percentual de redução da base de cálculo efetiva
	VBCEfet         float64 `json:"vBCEfet,omitempty"`         // Valor da base de cálculo efetiva
	PICMSEfet       float64 `json:"pICMSEfet,omitempty"`       // Alíquota do ICMS efetiva
	VICMSEfet       float64 `json:"vICMSEfet,omitempty"`       // Valor do ICMS efetivo
}

func (v *ICMSSN500) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:            v.Orig,
		CSOSN:           v.CSOSN,
		VBCSTRet:        v.VBCSTRet,
		PST:             v.PST,
		VICMSSubstituto: v.VICMSSubstituto,
		VICMSSTRet:      v.VICMSSTRet,
		VBCFCPSTRet:     v.VBCFCPSTRet,
		PFCPSTRet:       v.PFCPSTRet,
		VFCPSTRet:       v.VFCPSTRet,
		PRedBCEfet:      v.PRedBCEfet,
		VBCEfet:         v.VBCEfet,
		PICMSEfet:       v.PICMSEfet,
		VICMSEfet:       v.VICMSEfet,
	}, true
}

// ICMSSN900 é o grupo ICMSSN900 do XSD.
type ICMSSN900 struct {
	Orig        int     `json:"orig"`                  // origem da mercadoria
	CSOSN       string  `json:"CSOSN"`                 // Tributação pelo ICMS 900 - Outros(v2.0)
	ModBC       int     `json:"modBC,omitempty"`       // Modalidade de determinação da BC do ICMS
	VBC         float64 `json:"vBC,omitempty"`         // Valor da BC do ICMS
	PRedBC      float64 `json:"pRedBC,omitempty"`      // Percentual de redução da BC
	PICMS       float64 `json:"pICMS,omitempty"`       // Alíquota do ICMS
	VICMS       float64 `json:"vICMS,omitempty"`       // Valor do ICMS
	ModBCST     int     `json:"modBCST,omitempty"`     // Modalidade de determinação da BC do ICMS ST
	PMVAST      float64 `json:"pMVAST,omitempty"`      // Percentual da Margem de Valor Adicionado ICMS ST
	PRedBCST    float64 `json:"pRedBCST,omitempty"`    // Percentual de redução da BC ICMS ST
	VBCST       float64 `json:"vBCST,omitempty"`       // Valor da BC do ICMS ST
	PICMSST     float64 `json:"pICMSST,omitempty"`     // Alíquota do ICMS ST
	VICMSST     float64 `json:"vICMSST,omitempty"`     // Valor do ICMS ST
	VBCFCPST    float64 `json:"vBCFCPST,omitempty"`    // Valor da Base de cálculo do FCP
	PFCPST      float64 `json:"pFCPST,omitempty"`      // Percentual de FCP retido por substituição tributária
	VFCPST      float64 `json:"vFCPST,omitempty"`      // Valor do FCP retido por substituição tributária
	PCredSN     float64 `json:"pCredSN,omitempty"`     // Alíquota aplicável de cálculo do crédito
	VCredICMSSN float64 `json:"vCredICMSSN,omitempty"` // Valor crédito do ICMS que pode ser aproveitado nos termos do art
}

func (v *ICMSSN900) grupo() (icmsGrupo, bool) {
	if v == nil {
		return icmsGrupo{}, false
	}
	return icmsGrupo{
		Orig:        v.Orig,
		CSOSN:       v.CSOSN,
		ModBC:       v.ModBC,
		VBC:         v.VBC,
		PRedBC:      v.PRedBC,
		PICMS:       v.PICMS,
		VICMS:       v.VICMS,
		ModBCST:     v.ModBCST,
		PMVAST:      v.PMVAST,
		PRedBCST:    v.PRedBCST,
		VBCST:       v.VBCST,
		PICMSST:     v.PICMSST,
		VICMSST:     v.VICMSST,
		VBCFCPST:    v.VBCFCPST,
		PFCPST:      v.PFCPST,
		VFCPST:      v.VFCPST,
		PCredSN:     v.PCredSN,
		VCredICMSSN: v.VCredICMSSN,
	}, true
}

// icmsGrupo é a forma achatada que a seção [ICMSnnn] do INI recebe: a
// biblioteca lê todos os campos numa seção só e escolhe o grupo do XML pelo CST.
type icmsGrupo struct {
	AdRemICMS       float64
	AdRemICMSRet    float64
	AdRemICMSReten  float64
	CBenefRBC       string
	CSOSN           string
	CST             string
	IndDeduzDeson   *int
	ModBC           int
	ModBCST         int
	MotDesICMS      int
	MotDesICMSST    int
	MotRedAdRem     int
	Orig            int
	PBCOp           float64
	PCredSN         float64
	PDif            float64
	PFCP            float64
	PFCPDif         float64
	PFCPST          float64
	PFCPSTRet       float64
	PICMS           float64
	PICMSEfet       float64
	PICMSST         float64
	PMVAST          float64
	PRedAdRem       float64
	PRedBC          float64
	PRedBCEfet      float64
	PRedBCST        float64
	PST             float64
	QBCMono         float64
	QBCMonoRet      float64
	QBCMonoReten    float64
	UFST            string
	VBC             float64
	VBCEfet         float64
	VBCFCP          float64
	VBCFCPST        float64
	VBCFCPSTRet     float64
	VBCST           float64
	VBCSTDest       float64
	VBCSTRet        float64
	VCredICMSSN     float64
	VFCP            float64
	VFCPDif         float64
	VFCPEfet        float64
	VFCPST          float64
	VFCPSTRet       float64
	VICMS           float64
	VICMSDeson      float64
	VICMSDif        float64
	VICMSEfet       float64
	VICMSMono       float64
	VICMSMonoDif    float64
	VICMSMonoOp     float64
	VICMSMonoRet    float64
	VICMSMonoReten  float64
	VICMSOp         float64
	VICMSST         float64
	VICMSSTDeson    float64
	VICMSSTDest     float64
	VICMSSTRet      float64
	VICMSSubstituto float64
}

// escolhido devolve o grupo preenchido e quantos estavam preenchidos. Mais de
// um é pedido contraditório, que a validação recusa antes de chegar aqui.
func (i ICMS) escolhido() (g icmsGrupo, n int) {
	for _, v := range []interface{ grupo() (icmsGrupo, bool) }{
		i.ICMS00,
		i.ICMS02,
		i.ICMS10,
		i.ICMS15,
		i.ICMS20,
		i.ICMS30,
		i.ICMS40,
		i.ICMS51,
		i.ICMS53,
		i.ICMS60,
		i.ICMS61,
		i.ICMS70,
		i.ICMS90,
		i.ICMSPart,
		i.ICMSST,
		i.ICMSSN101,
		i.ICMSSN102,
		i.ICMSSN201,
		i.ICMSSN202,
		i.ICMSSN500,
		i.ICMSSN900,
	} {
		if gv, ok := v.grupo(); ok {
			g, n = gv, n+1
		}
	}
	return g, n
}
