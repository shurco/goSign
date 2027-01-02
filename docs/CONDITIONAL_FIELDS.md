# Conditional Fields

**Last Updated**: 2027-01-02

## Overview

Conditional fields allow you to show, hide, require, or disable fields based on values of other fields using AND/OR logic.

## Supported Operators

- **equals** - Field value equals specified value
- **not_equals** - Field value does not equal specified value
- **contains** - Field value contains specified text (for text fields)
- **not_contains** - Field value does not contain specified text
- **greater_than** - Field value is greater than the specified number or date
- **less_than** - Field value is less than the specified number or date
- **is_empty** - Field is empty or not filled
- **is_not_empty** - Field has a value

## Supported Actions

- **show** - Show field when condition is met
- **hide** - Hide field when condition is not met
- **require** - Make field required when condition is met
- **disable** - Disable field when condition is met

## Logic Operators

- **AND** - All conditions in group must be true
- **OR** - At least one condition in group must be true

## How the rules are applied

The page of the signer applies the rules while the signer types. The server applies the same rules again when the signer signs. If a required answer is missing, it refuses the signature with `fields_invalid`.

- A hidden or disabled field counts as unanswered in the rules of other fields, even if somebody filled it in before. So `is_empty` is true for it.
- A text that has only spaces counts as empty.
- `greater_than` and `less_than` compare two values of the form `YYYY-MM-DD` as dates, and everything else as numbers.
- `equals` is strict: letter case counts, and the number `5` is not the text `"5"`.
- A rule can use the answer of another signer only if that person signs earlier. Later signers see the answers of the ones before them.
- A document whose rules use an unknown field or depend on each other in a circle cannot be sent.

## Examples

In the form of a template or a document, each field keeps its rules in `rules`. `match` is `all` (AND) or `any` (OR).

### Simple Show/Hide
Show "Company Name" only when "Account Type" equals "Business":

```json
{
  "id": "company_name",
  "rules": [{
    "action": "show",
    "match": "all",
    "when": [{ "field_id": "account_type", "op": "equals", "value": "Business" }]
  }]
}
```

### Multiple Conditions (AND)
Require "Tax ID" when account type is "Business" AND country is "US":

```json
{
  "id": "tax_id",
  "rules": [{
    "action": "require",
    "match": "all",
    "when": [
      { "field_id": "account_type", "op": "equals", "value": "Business" },
      { "field_id": "country", "op": "equals", "value": "US" }
    ]
  }]
}
```

### Multiple Conditions (OR)
Show "Discount Code" when total is greater than 1000 OR user type is "Premium":

```json
{
  "id": "discount_code",
  "rules": [{
    "action": "show",
    "match": "any",
    "when": [
      { "field_id": "total", "op": "greater_than", "value": 1000 },
      { "field_id": "user_type", "op": "equals", "value": "Premium" }
    ]
  }]
}
```

## Setting conditions in the editor

1. Open the settings of a field in the template editor.
2. In the conditions, add a rule. Choose the action and whether all or any of its conditions must hold.
3. For each condition, choose a field, a comparison and a value. The editor offers only the comparisons that fit the type of the field. It does not offer a field that would make a circle or that is answered by a later signer.
4. "Try it" lets you make up answers and see what the signer would see. Nothing is saved.

## Best Practices

- Keep conditions simple and clear
- Test all condition combinations
- Avoid deep nesting of conditions
- Use descriptive field names
- Document complex conditional logic
