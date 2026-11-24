# Introduction {#sec:intro}

Delegated agents act with borrowed authority [@smith2020]. We ask whether
binding each effect to its origin reduces unauthorized effects.[^scope]

[^scope]: Local fixtures only; no production agents.

# Methods {#sec:methods}

We compare two policies over $n = 35$ cases:

$$
\Delta = p_{\text{baseline}} - p_{\text{bound}}
$$ {#eq:delta}

1. Run every case under both policies.
2. Count unauthorized effects.
   - Ignore cases that never reach a tool.

```python
effects = [run(case, policy) for case in cases]
```

# Results {#sec:results}

![Unauthorized effects by policy.](figures/result.png){#fig:result width=60%}

@fig:result and @tbl:main summarize @eq:delta.

| Policy | Cases | Effects |
|:-------|------:|--------:|
| Baseline | 35 | 6 |
| Origin-bound | 35 | **0** |

Table: Observed effects. {#tbl:main}

> Zero observed effects is not proof of zero risk.

- [x] Method locked
- [ ] External replication
