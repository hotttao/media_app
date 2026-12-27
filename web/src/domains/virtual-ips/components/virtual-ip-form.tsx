// From ui_workflow/src/domains/virtual-ips/components/virtual-ip-form.tsx.
// Support both the original persona_profile message and explicit flat fields.
import { Heart, Ruler, UserRound } from "lucide-react";
import { type Control, FieldGroup, type ProfileProps } from "../../../foundation/components/profile-fields";

const textFields = [
  ["education", "学历"],
  ["major", "专业"],
  ["city", "城市"],
  ["occupation", "职业"],
  ["income_level", "收入水平"],
  ["basic_setting", "基础设定"],
  ["family_background", "家庭背景"],
  ["personality", "性格"],
  ["catchphrase", "口头禅"],
  ["small_habit", "小习惯"],
  ["hobbies", "兴趣爱好"],
];
const numberFields = [
  ["age", "年龄", "岁"],
  ["height", "身高", "cm"],
  ["weight", "体重", "kg"],
  ["bust", "胸围", "cm"],
  ["waist", "腰围", "cm"],
  ["hip", "臀围", "cm"],
];

export function VirtualIpForm(props: ProfileProps) {
  const basic: Control[] = [];
  const body: Control[] = [];
  const background: Control[] = [];
  const other: Control[] = [];
  for (const field of props.fields) {
    const key = field.name.replace(/^persona_profile\./, "");
    const number = numberFields.find(([name]) => name === key);
    const text = textFields.find(([name]) => name === key);
    if (number && !field.repeated && ["int32", "int64", "float", "double"].includes(field.type)) {
      body.push({ field, label: `${number[1]} (${number[2]})` });
    } else if (field.type === "string" && !field.repeated) {
      if (key === "gender") basic.push({ field, label: "性别", gender: true });
      else if (field.name === "name") basic.push({ field, label: "人物名称" });
      else if (field.name === "description") basic.push({ field, label: "人物描述", rows: 3 });
      else if (text)
        background.push({
          field,
          label: text[1],
          rows: key === "basic_setting" || key === "family_background" || key === "personality" ? 4 : 2,
        });
      else other.push({ field, label: field.name });
    } else other.push({ field, label: field.name });
  }
  return (
    <>
      <FieldGroup {...props} title="基本信息" icon={UserRound} controls={basic} />
      <FieldGroup {...props} title="年龄与体态" icon={Ruler} controls={body} />
      <FieldGroup {...props} title="人物设定" icon={Heart} controls={background} />
      <FieldGroup {...props} title="其他声明字段" icon={UserRound} controls={other} />
    </>
  );
}
