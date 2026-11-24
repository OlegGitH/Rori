package manuscript

// Starter returns the opening text of a new article in the chosen format.
func Starter(format string) string {
	if format == "latex" {
		return latexStarter
	}
	return markdownStarter
}

const markdownStarter = `# Introduction {#sec:intro}

State the question, why it matters and what is already known [@key].
Replace @key with a cite key from the Bibliography page.

# Methods {#sec:methods}

Describe the protocol so someone else could repeat it. Link the locked
experiment, the dataset and the code.

Inline math such as $p < 0.05$ and numbered equations work:

$$
\hat{\beta} = (X^\top X)^{-1} X^\top y
$$ {#eq:ols}

# Results {#sec:results}

Report what happened, including negative and unexpected results.
Upload figures on the Files page, then show them like this:

![What the figure shows, in one sentence.](figures/result.png){#fig:result width=70%}

@fig:result summarizes the main comparison.

| Condition | n | Effect |
|-----------|--:|-------:|
| Control   | 0 | 0.00   |
| Treatment | 0 | 0.00   |

Table: Replace with your measured values. {#tbl:main}

# Discussion {#sec:discussion}

Interpret the results, state the limitations and what the results do not show.
`

const latexStarter = `\documentclass[11pt]{article}
\usepackage{iftex}
\ifPDFTeX
  \usepackage[utf8]{inputenc}
  \usepackage[T1]{fontenc}
  \usepackage{lmodern}
\else
  \usepackage{fontspec}
\fi
\usepackage[margin=1in]{geometry}
\usepackage{amsmath,amssymb,graphicx,booktabs}
\usepackage[round]{natbib}
\usepackage[hidelinks]{hyperref}

\title{Article title}
\author{Your name}
\date{}

\begin{document}
\maketitle

\begin{abstract}
One paragraph: question, method, main result, limitation.
\end{abstract}

\section{Introduction}\label{sec:intro}
State the question and what is known \citep{key}.

\section{Methods}\label{sec:methods}
\begin{equation}\label{eq:ols}
  \hat{\beta} = (X^\top X)^{-1} X^\top y
\end{equation}

\section{Results}\label{sec:results}
% Upload figures/result.png on the Files page, then:
% \begin{figure}[htbp]\centering
%   \includegraphics[width=0.7\linewidth]{figures/result.png}
%   \caption{What the figure shows.}\label{fig:result}
% \end{figure}

\section{Discussion}\label{sec:discussion}
Limitations and what the results do not show.

\bibliographystyle{plainnat}
\bibliography{references}
\end{document}
`
