import { MailOutlined } from "@ant-design/icons";
import { Form, Input } from "antd";

export function EmailField({ readOnly = false }: { readOnly?: boolean }) {
  return (
    <Form.Item
      label="邮箱"
      name="email"
      rules={[{ required: true, type: "email", message: "请输入有效邮箱" }]}
    >
      <Input
        prefix={<MailOutlined />}
        placeholder="name@example.com"
        readOnly={readOnly}
        autoComplete="email"
      />
    </Form.Item>
  );
}
