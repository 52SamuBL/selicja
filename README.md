# SelicJá

Aplicativo para Windows 11 que consulta a Selic acumulada no mês (série 4390 do Banco Central) e a Selic diária (série 11), retornando percentual, fator do mês, fator acumulado no período e índice SIGEC.

## Especificação

- Séries mensais desde 1998; pesquisa sempre por mês e ano.
- O último mês é sempre o anterior ao mês da consulta.
- Cálculo do mês isolado ou fator e percentual acumulado por período de início e fim.
- No mês de referência o fator é sempre 1, na forma do art. 37-A da Lei nº 10.522/2002.
- Índice SIGEC, conforme a documentação de atualização do índice Selic no SIGEC (Anatel): `=ARRED((fator-1)*100; 4)`, com índice 1 para o mês corrente/de referência. O fator mensal preciso é o produto diário da série 11.

## Versões

- 1.0.0: consulta da série 4390, percentual e fator acumulado, instalador MSI.
- 1.1.0: índice SIGEC a partir do fator mensal preciso (série 11).

## Fonte

Banco Central do Brasil, Sistema Gerenciador de Séries Temporais (SGS), séries 4390 e 11, pela interface pública de dados.

## Rotina de compilação

Análoga à do Podcaspple, por determinação de Samuel em 2027-01-01: requisito esquematizado com prévias aprovadas antes de programar e de compilar, só a prévia aprovada aplicada exatamente, publicação só com autorização expressa e código ao GitHub em toda versão nova. Testes em ambiente Windows dispensados por enquanto, por falta de ambiente; a conferência no aparelho dele é a prova.
- 1.2.0: seleção de mês por nome, versão no título da janela, um único executável no arquivo compactado.
- 1.2.1: correção do campo de ano. 1.2.2: período máximo de 10 anos e janelas na série diária. 1.2.3: largura máxima de 1200 pixels.
- 1.3.0: copiar célula, linha ou tudo para a área de transferência.
- 1.3.1: cópia pela área de transferência do Windows e notação brasileira (vírgula decimal).
- 1.3.2: cópia direta com histórico do Windows (Win+V). 1.3.3: mês e ano correntes como critério inicial e final.
- 1.4.0: mês da consulta acumula com índice 1 (1,00%), art. 37-A da Lei 10.522/2002 c/c art. 61, § 3º, da Lei 9.430/1996.
- 1.5.0: ícone com símbolos da Anatel e do Banco Central entremeados por cifrão verde.
- 1.5.1: mês corrente fora da consulta à interface, sem erro 404.
- 1.6.0: desenho orientado ao Windows 11 e ícone na barra de título.
- 1.6.1: retorno à interface anterior, com ícone na barra de título.
- 1.6.2: ícone da barra de título pelo identificador correto do recurso.

## Rotina de teste (Samuel, 2027-01-01)
Wine como ambiente de teste auditável antes de disponibilizar o arquivo para baixar, rotina igual à do Podcaspple: requisito esquematizado, prévia aprovada, testes próprios no Wine com captura de evidência, publicação só com autorização expressa, código ao GitHub em toda versão nova. Wine não é Windows 11: desenho pode divergir e isso é declarado.
Visual pretendido: fundo com mescla da cor de fundo e semitransparência, cores claras, tabelas discerníveis, como FluentFlyout e Calendário nas capturas de Samuel.
- 1.7.0: fundo em tom claro da cor do tema do Windows, testado no Wine.
