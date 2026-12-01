# Глава 14: Сравнение отчётов (Diff)

Сравнение двух отчётов отвечает на вопрос: «Стало лучше или хуже?»

## Что сравнивается

- **USE-метрики**: утилизация, насыщение, ошибки (delta > 5% = значимое)
- **Гистограммы**: P99 латентность
- **Аномалии**: новые vs исчезнувшие

## Классификация

- **Stable**: delta < 5%
- **Improvement**: delta < -5%
- **Regression**: delta > 5%

```bash
melisa diff baseline.json current.json --json    # structured JSON на stdout
melisa diff baseline.json current.json -o diff.json  # JSON-файл
```

`LoadReport` восстанавливает конкретные типы payload, поэтому CPU percentages, load average, context switches и memory major faults сравниваются корректно, а не теряются в generic JSON map. Изменения сортируются по category/metric, повторные сравнения одинаковых входов byte-identical. Несовпадения hostname, profile и schema version записываются в `warnings` в JSON и выводятся строками `WARNING:` в тексте.

---

*Далее: [Глава 15 — Оркестратор](15-orchestrator.md)*
